# Plannedllel: Design & Implementation Plan

## 1. Implementation Target & Module Location

All work for this feature will be implemented in:
**`execllel/plannedllel/`**

- **Go Package:** `package plannedllel`
- **Module Import Path:** `github.com/infinity6-ai/execllel/plannedllel`
- **Underlying Dependency:** `github.com/infinity6-ai/execllel/execllel` (100% UNTOUCHED)

---

## 2. Architectural Principles

**Plannedllel** is a declarative DAG (Directed Acyclic Graph) process orchestration engine layered on top of **`execllel`**.

### Separation of Concerns
- **`execllel` (Complete Low-Level Execution Engine):**
  - Provides process management, process groups, timeouts, SIGTERM/SIGKILL, streaming I/O, concurrency semaphore, and per-process `BeforeProcess` / `AfterProcess` hooks.
  - Requires no further changes; fully tested and independent.
- **`execllel/plannedllel/` (High-Level DAG & Planning Engine):**
  - Manages dependency resolution, default chaining rules, cycle detection, and DAG scheduling.
  - Defines its own `plannedllel.Command`, `plannedllel.Plan`, and `plannedllel.Result`.
  - Dispatches tasks to `execllel.Execllel` only when their dependencies have completed, eliminating semaphore deadlock risks.

---

## 3. Plan, Command, & Result Models

Located in `execllel/plannedllel/plannedllel.go`:

```go
package plannedllel

import (
    "context"
    "time"

    "github.com/infinity6-ai/execllel/execllel"
)

// Command pairs an execllel.Command with its DAG execution dependencies and error handling policy.
type Command struct {
    Command      execllel.Command `json:"command"`
    Dependencies []string         `json:"dependencies,omitempty"`
    IgnoreError  bool             `json:"ignore_error,omitempty"`
}

// Plan defines a batch of planned commands with DAG dependencies, concurrency, and environment settings.
type Plan struct {
    Name           string                                                  `json:"name,omitempty"`
    MaxConcurrency int                                                     `json:"max_concurrency,omitempty"`
    BaseDir        string                                                  `json:"base_dir,omitempty"`
    Env            []string                                                `json:"env,omitempty"`
    BeforeProcess  func(cmd *Command) error                                `json:"-"`
    AfterProcess   func(res *Result) (ignoreError bool, err error)         `json:"-"`
    Commands       []Command                                               `json:"commands"`

    // Results is populated upon return of Run().
    Results        []Result                                                `json:"results,omitempty"`
}

// Result captures the outcome of a planned command execution.
type Result struct {
    Command   *Command                `json:"command"`
    IsSkipped bool                    `json:"is_skipped"`
    Result    *execllel.CommandResult `json:"result,omitempty"`
}

// Run executes the plan to completion, blocking until all tasks finish or are cancelled.
// It populates plan.Results and returns the first encountered unignored execution or DAG error.
func Run(ctx context.Context, plan *Plan) error
```

### Purpose of Lifecycle Hooks:
- **`BeforeProcess func(cmd *Command) error`**:
  - Invoked right before `cmd.Command` is pushed to `execllel.Execllel`.
  - If it returns an error, process launch is aborted and the task is marked as `StatusFailed`.
  - Allows callers to:
    - Dynamically attach custom `Stdout` / `Stderr` writers (e.g. prefixing logs with `[cmd-id]`).
    - Modify `cmd.Command.Dir` or append dynamic environment variables (`cmd.Command.Env`).
    - Inspect dependencies, acquire locks, or fetch credentials at runtime.
- **`AfterProcess func(res *Result) (ignoreError bool, err error)`**:
  - Invoked immediately after a command finishes execution (or is skipped).
  - If executed: `res.IsSkipped == false`, and `res.Result` contains the `*execllel.CommandResult` (with `Status`, `ExitCode`, `StartTime`, `EndTime`, and `ErrMessage`).
  - If skipped: `res.IsSkipped == true`, and `res.Result == nil`.
  - Returning `ignoreError: true` suppresses process failure from skipping downstream dependents or failing `Run()`. (Defaults to `cmd.IgnoreError` if hook is `nil`).
  - Returning `err != nil`:
    - If `ignoreError: false` and command failed, errors are joined via `fmt.Errorf("%w; %w", processErr, hookErr)`.
    - If command succeeded, marks task as `StatusFailed` with the hook error.
  - Allows callers to:
    - Close writers/files opened in `BeforeProcess` and verify post-conditions.
    - Dynamically decide based on `res.Result.ExitCode` whether to ignore or fail.
    - Log completion status or skip notifications in real time.

---

## 4. Dependency Resolution Rules

1. **Default Sequential Chaining (Omitted / Nil Dependencies)**:
   - If `Dependencies` is `nil` (or omitted from JSON):
     - For the first command in the slice (`index == 0`): It has **no dependencies** and runs immediately.
     - For any subsequent command (`index > 0`): It automatically depends on the preceding command's ID (`commands[index - 1].Command.ID`).
2. **Explicit Root / Independent Marker (`["-"]`)**:
   - If `Dependencies` is `[]string{"-"}`:
     - The command declares that it has **no dependencies** on any other command.
     - Scheduled as an independent entry node of the DAG and starts immediately at the beginning (subject to `MaxConcurrency`).
3. **Explicit Named Dependencies**:
   - If `Dependencies` contains explicit command IDs (e.g., `[]string{"compile", "codegen"}`):
     - The command depends strictly on those specified tasks.
     - Executes only after all listed dependencies reach `StatusCompleted`.
4. **Empty Slice (`[]string{}`)**:
   - Treated the same as `["-"]` (no dependencies) for compatibility with JSON parsers.

---

## 5. Execution Semantics & Zero Changes to `execllel`

### How `plannedllel.Run` Executes:
1. **DAG Preprocessing & Validation:**
   - Normalizes IDs (`"0"`, `"1"`, ... if `cmd.Command.ID == ""`).
   - Resolves all implicit dependencies (rule 1, 2, 3, 4).
   - Validates uniqueness, missing references, self-dependencies, and cycles.
2. **Environment & BaseDir Cascading:**
   - If `plan.BaseDir != ""` and `cmd.Command.Dir == ""`, sets `cmd.Command.Dir = plan.BaseDir`.
   - If `len(plan.Env) > 0`, prepends `plan.Env` to `cmd.Command.Env`.
3. **Execution Pool:**
   - Creates `pool := execllel.New(ctx, execllel.Options{MaxConcurrency: plan.MaxConcurrency})`.
   - Ensures pool cleanup via `defer pool.Close()`.
4. **DAG Scheduling Loop:**
   - Ready tasks (whose dependencies are all `StatusCompleted`) invoke `plan.BeforeProcess(&cmd)` (if defined) and are then dispatched via `pool.Push(cmd.Command)`.
   - Once a task finishes (or is skipped/failed), `plan.AfterProcess(&res)` is invoked (if defined).
   - Downstream dependents are notified immediately via Go channels.
5. **Cascading Failure & Skips:**
   - If a dependency fails (`StatusFailed`) and `cmd.Command.IgnoreError` is `false`:
     - Downstream dependent tasks are **never pushed to `execllel`**.
     - Their results are recorded with `IsSkipped: true` and `Result: nil`.
6. **Completion & Cleanup:**
   - Blocks until all commands in the plan finish executing or are skipped.
   - Populates `plan.Results` in the original slice order.
   - Returns the first encountered unignored error (if any).

---

## 6. DAG Preprocessing & Validation

Before launching any processes, `plannedllel` validates the graph:
1. **ID Normalization**:
   - Generates deterministic IDs (`"0"`, `"1"`, ...) for commands where `cmd.Command.ID == ""`.
2. **ID Uniqueness**:
   - Verifies all command IDs are distinct (`ErrDuplicateCommandID`).
3. **Reference Integrity**:
   - Verifies that all IDs listed in `Dependencies` exist in the command slice (`ErrDependencyNotFound`).
4. **Self-Dependency Check**:
   - Rejects self-referential commands (`ErrSelfDependency`).
5. **Cycle Detection**:
   - Runs topological sort (Kahn's algorithm).
   - Detects cycles and returns `ErrCircularDependency` with the exact cycle path (e.g. `A -> B -> C -> A`).

---

## 7. Package Layout in Monorepo

```
execllel/
├── cmdexecllel/                      # CLI root commands
├── execllel/                         # Core low-level process execution pool (UNTOUCHED)
│   ├── execllel.go                   # Process pool & concurrency management
│   ├── execllel_job.go               # Job handle & lifecycle
│   └── execllel_unit_test.go
├── plannedllel/                      # IMPLEMENTATION TARGET
│   ├── plannedllel.go                 # Plan, Command, Result, Run(), BeforeProcess
│   ├── plannedllel_dag.go             # Dependency resolution, DAG validation, cycle detection
│   ├── plannedllel_unit_test.go       # Unit tests for Run(), BeforeProcess, lifecycle
│   └── plannedllel_dag_unit_test.go   # Unit tests for DAG resolution & cycle detection
└── internal/cmd/run/                 # CLI 'run' command powered by plannedllel.Run()
```

---

## 8. Implementation Roadmap

1. **Phase 1: DAG Resolution & Validation (`execllel/plannedllel/plannedllel_dag.go`)**
   - Implement `Command`, `Plan`, `Result` models and validation errors.
   - Implement dependency expansion rule: `index == 0` (none), `index > 0` (prev), `["-"]` (none), explicit IDs.
   - Implement cycle detection and validation errors (`ErrCircularDependency`, `ErrDependencyNotFound`, `ErrDuplicateCommandID`).
   - Unit tests covering all graph scenarios in `execllel/plannedllel/plannedllel_dag_unit_test.go`.

2. **Phase 2: Execution Engine (`execllel/plannedllel/plannedllel.go`)**
   - Implement `Plan` struct and `Run(ctx context.Context, plan *Plan) error`.
   - Implement `BeforeProcess func(cmd *Command)` invocation before dispatching to `execllel`.
   - Dispatch ready tasks, track completion channels, cascade skips on dependency failure.
   - Unit tests in `execllel/plannedllel/plannedllel_unit_test.go` covering linear chains, independent parallel roots (`["-"]`), diamond DAGs, `BeforeProcess` customization, and failure cascades.

3. **Phase 3: CLI Integration & Verification**
   - Update `internal/cmd/run` to use `plannedllel.Run()`.
   - Run monorepo test suites (`./comp.sh execllel test` and `./build.sh test`).
