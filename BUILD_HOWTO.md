# Building Go Projects with `_build`: The Complete Guide for LLMs and Developers

This guide explains the **`_build` pattern**—an idiomatic, zero-dependency, pure-Go build tool and task orchestration architecture for Go repositories.

When implementing or refactoring repository build systems, developers and LLMs should use this document as the reference architecture for creating modern, maintainable, cross-platform build tooling powered by `execllel`, `pipellel`, and `procs`.

---

## 1. Overview & Core Philosophy

Traditional build systems often rely on external tools like `make`, `rake`, `npm`, or complex shell scripts. These introduce portability issues across operating systems (especially Windows), require external runtime dependencies, and offer poor support for concurrent task execution, dynamic DAGs, and structured output capture.

The **`_build` pattern** replaces these tools with a self-contained Go application residing inside the repository:

- **100% Go-native:** Requires only the standard Go toolchain already used by the project.
- **Cross-platform:** Runs identically on Linux, macOS, and Windows.
- **Parallel by default:** Powered by `execllel` and `execpool` for high-throughput concurrent process execution with thread-safe output streaming.
- **DAG Dependency Graph:** Powered by `pipellel` to define task dependencies, parallel join nodes, and subgroup commands.
- **Virtual Go Procs:** Powered by `procs` to execute Go functions as isolated OS child processes with process isolation, signal trapping, and stdout/stderr capture without shell dependencies.
- **Automatic CLI Generation:** Generates a full Cobra command-line interface with subcommands, flags, and help menus directly from the task graph.

---

## 2. The Underscore Directory Convention (`_build/`)

### Why the `_` Prefix Matters
In the Go toolchain, any directory whose name begins with an underscore (`_`) or dot (`.`) is **ignored** by Go's recursive wildcard package pattern (`./...`).

This is a critical architectural guarantee:
1. **No Circular Dependencies:** Running `go test ./...` or `go build ./...` in the root of the project will **not** attempt to compile or test `_build/main.go` as part of the library.
2. **Dependency Isolation:** Build-specific dependencies (such as Cobra or packaging tools) do not bleed into standard library consumers.
3. **Explicit Invocation:** The build tool can still be directly targeted using `go run ./_build` or tested using `go test ./_build/internal/...`.

### The Universal Entry Point (`build.sh`)
To give developers and CI systems a frictionless command (`./build.sh <task>`), place a small, portable shell script in the repository root:

```bash
#!/bin/bash -e

cd "$(dirname "$0")"
exec go run ./_build "$@"
```

> **Note on Windows:** Windows developers can run `go run ./_build <task>` directly, or use Git Bash / WSL to invoke `./build.sh`.

---

## 3. Directory Layout

A standard repository employing the `_build` pattern uses the following structure:

```
my-repo/
├── build.sh                   # Root entry point script
├── go.mod
├── go.sum
├── ... (application code)
└── _build/                    # Ignored by 'go test ./...'
    ├── main.go                # Build tool entry point (package main)
    └── internal/              # Private packages scoped ONLY to the build tool
        ├── dist/              # Distribution and archive packaging logic
        │   ├── dist.go
        │   └── dist_unit_test.go
        ├── ghrelease/         # GitHub Releases publisher logic
        │   ├── ghrelease.go
        │   └── ghrelease_unit_test.go
        └── versioninc/        # Automated SemVer bumper logic
            ├── versioninc.go
            └── versioninc_unit_test.go
```

### Why `_build/internal/`?
Go enforces an `internal` package boundary. Any package under `_build/internal/`:
- Can **only** be imported by packages rooted at `_build`.
- Cannot be imported by the root application code (`cmd/`, `pkg/`, etc.).
- Cannot be imported by external consumers of the Go module.
- Can have its own unit tests (`*_unit_test.go`) that run cleanly via `go test ./_build/internal/...`.

---

## 4. Architectural Building Blocks

The `_build` system relies on four primary packages from `github.com/infinity6-ai/execllel`:

```
┌─────────────────────────────────────────────────────────────┐
│                      _build/main.go                         │
├─────────────────────────────────────────────────────────────┤
│  pipellelcmd  │ Cobra CLI integration & flag binding        │
├───────────────┼─────────────────────────────────────────────┤
│   pipellel    │ Hub, Pipes, DAG resolution, Task lifecycle   │
├───────────────┼─────────────────────────────────────────────┤
│     procs     │ Virtual Go Programs (New, NewV, Init)       │
├───────────────┼─────────────────────────────────────────────┤
│   execllel    │ High-level Runner, Prefixed Streaming       │
├───────────────┼─────────────────────────────────────────────┤
│   execpool    │ Low-level OS Process Management & Concurrency│
└─────────────────────────────────────────────────────────────┘
```

### 1. `procs`: Virtual Go Programs
`procs` turns Go functions into virtual commands that run as real OS processes via binary re-execution (`os.Executable()`).

#### Why Use `procs` Instead of Shell Scripts?
- **Cross-Platform Cleanliness:** `os.RemoveAll("target")` works on Windows, Linux, and macOS without needing `rm -rf`.
- **True Process Isolation:** Runs with its own PID, memory space, and environment. A panic or segfault in a task will not crash the runner process.
- **Process Group Control:** Can be killed cleanly via `SIGTERM` / `SIGKILL` and respects process group timeouts.
- **Prefixed Capture:** Standard Go `fmt.Println` or `os.Stdout` writes are automatically captured and prefixed by `execllel`.

#### How `procs` Works:
1. `procs.Init()` **must** be called at the very beginning of `main()`:
   ```go
   func main() {
       if procs.Init() {
           return
       }
       // ... standard build tool setup
   }
   ```
2. Virtual procs are registered package-wide:
   ```go
   // procs.NewV for void functions (panics are caught and exit with code 1)
   var cleanProc = procs.NewV("clean.llel", func() {
       must.Must(os.RemoveAll("bin"))
       must.Must(os.RemoveAll("target"))
   })

   // procs.New for functions returning error
   var distProc = procs.New("dist.llel", func() error {
       return dist.Package("target/bin", "target/dist")
   })
   ```
3. In pipelines, invoke them by name via `proc.Name()`:
   ```go
   r.Cmd("id:clean", cleanProc.Name()).MustWait()
   ```

### 2. `pipellel`: DAG Task Runner
`pipellel` manages tasks, dependencies, and execution graphs:

- **`hub := pipellel.NewHub()`**: Creates the central pipeline registry.
- **`hub.PipeV(name, fn)`**: Defines a void task that receives a `context.Context` and `*execllel.Runner`. Panics automatically fail the task.
- **`hub.Pipe(name, fn)`**: Defines a task returning an `error`.
- **`hub.Pipes(name, deps...)`**: Defines a composite meta-pipeline that runs multiple dependencies concurrently (e.g. `verify`, `test`, `all`).
- **`.DependsOn(parents...)`**: Specifies upstream dependencies. `pipellel` guarantees parents run to completion before the child starts. Independent branches run concurrently.
- **`.WithDesc(text)`**: Adds a human-readable description for the CLI `--help` menu.
- **`.WithGroup(group)`**: Groups subcommands under a parent CLI command.

### 3. `execllel`: Concurrent Execution & Prefix Capture
Inside each pipe, the `*execllel.Runner` executes commands:

```go
clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {
    // r.Cmd accepts "id:<name>" as an optional first parameter for prefixed logging
    r.Cmd("id:clean", cleanProc.Name()).MustWait()
})
```

Multiple commands can be launched concurrently within a single pipe:
```go
verify := hub.PipeV("verify", func(ctx context.Context, r *execllel.Runner) {
    test := r.Cmd("id:test", "go", "test", "./...")
    lint := r.Cmd("id:lint", "go", "vet", "./...")
    execllel.MustWaitAll(test, lint) // Wait for both in parallel
})
```

### 4. `must`: Idiomatic Panic-on-Error Flow
Build scripts prioritize failing fast on the first unexpected error. Rather than writing repetitive `if err != nil` checks:

- Use `must.Must(err)` to panic immediately if `err != nil`.
- Use `must.Must1(val, err)` to unwrap a return value or panic on error.
- At the top of `main()`, `defer execllel.CatchAndExit()` catches any panic, formats the error message, and exits cleanly with exit code 1 without dumping a messy Go runtime stack trace.

---

## 5. Complete Implementation Reference

Here is a full, production-grade template for `_build/main.go`:

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/infinity6-ai/execllel/pipellel/pipellelcmd"
	"github.com/infinity6-ai/execllel/procs"
)

// 1. Register Virtual Procs (pure-Go tasks)
var (
	cleanProc = procs.NewV("clean.llel", func() {
		must.Must(os.RemoveAll("bin"))
		must.Must(os.RemoveAll("target"))
	})
)

func main() {
	// 2. Anti-recursion guard and virtual proc dispatcher
	// Must be the first line in main()
	if procs.Init() {
		return
	}

	// 3. Clean panic recovery for CLI exit codes
	defer execllel.CatchAndExit()

	hub := pipellel.NewHub()

	// 4. Define Atomic Tasks
	clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:clean", cleanProc.Name()).MustWait()
	}).WithDesc("Remove build artifacts and temporary files")

	tidy := hub.PipeV("tidy", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:tidy", "go", "mod", "tidy").MustWait()
	}).WithDesc("Run go mod tidy")

	// 5. Define Test & Static Analysis Tasks
	test := hub.PipeV("test", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:test", "go", "test", "-run", "^TestUnit.*$", "./...").MustWait()
	}).WithDesc("Run unit tests")

	lint := hub.PipeV("lint", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:lint", "go", "vet", "./...").MustWait()
	}).WithDesc("Run go vet static analysis")

	// 6. Define Composite Meta-Pipes (DAG Forks and Joins)
	// verify runs test and lint concurrently
	verify := hub.Pipes("verify", test, lint).
		WithDesc("Run unit tests and linter in parallel")

	// build depends on verify passing first
	build := hub.PipeV("build", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:build", "CGO_ENABLED=0", "go", "build", "-ldflags=-s -w", "-o", "bin/app", ".").MustWait()
	}).DependsOn(verify).WithDesc("Compile local production binary")

	// all defines the complete lifecycle
	hub.Pipes("all", clean, tidy, build).
		WithDesc("Execute full lifecycle: clean -> tidy -> verify -> build")

	// 7. Mount into Cobra CLI
	cmd := pipellelcmd.New(hub, pipellelcmd.Options{
		Use:   "build",
		Short: "Project build tool and task runner",
	})

	must.Must(cmd.Execute())
}
```

---

## 6. Advanced Patterns

### Subgroups and Hierarchical CLI Commands
To avoid cluttering the root command list, group related tasks into command subgroups (e.g., `./build.sh compile linux amd64` or `./build.sh release tag`):

```go
compileGroup := pipellel.NewGroup("compile", "Cross-compilation targets")
linuxGroup := compileGroup.SubGroup("linux", "Linux targets")

compileLinuxAmd64 := hub.PipeV("compile-linux-amd64", func(ctx context.Context, r *execllel.Runner) {
    r.Cmd("id:compile-linux-amd64", "GOOS=linux", "GOARCH=amd64", "go", "build", "-o", "target/bin/app-linux-amd64", ".").MustWait()
}).WithGroup(linuxGroup).WithCmd("amd64").WithDesc("Compile Linux amd64 binary")

// Composite task to compile all Linux targets
hub.Pipes("compile-linux", compileLinuxAmd64).
    WithGroup(linuxGroup).WithCmd("all").WithDesc("Compile all Linux binaries")
```

### Passing CLI Flags and Arguments to Tasks
Custom CLI flags and positional arguments are configured directly alongside the pipe definition using `.WithFlags(...)` and `.WithArgs(...)`:

```go
var forceFlag bool
var targetEnvs []string

hub.PipeV("deploy", func(ctx context.Context, r *execllel.Runner) {
    for _, env := range targetEnvs {
        cmd := r.Command("deploy-tool", "--env", env)
        if forceFlag {
            cmd = cmd.WithArgs("--force")
        }
        r.Push(cmd).MustWait()
    }
}).
WithDesc("Deploy to target environments").
WithFlags(func(flags *pflag.FlagSet) {
    flags.BoolVarP(&forceFlag, "force", "f", false, "Force deployment")
}).
WithArgs(&targetEnvs, pipellelcmd.MinimumNArgs(1))
```

---

## 7. Guidelines for LLMs Generating `_build` Tooling

When an LLM is asked to implement or update a project's `_build` system, it must adhere to the following rules:

1. **Never name the directory without the underscore:** The directory must strictly be `_build/` so `go test ./...` ignores it.
2. **Always call `procs.Init()` first:** In `_build/main.go`, `if procs.Init() { return }` must be the very first statement inside `func main()`.
3. **Prefer `procs.NewV` over shell utilities:** Avoid spawning `rm`, `mkdir`, `cp`, `tar`, or `sed` through bash. Instead, write pure Go virtual procs using `os.RemoveAll`, `os.MkdirAll`, `archive/tar`, or Go packages. This guarantees true Windows and macOS compatibility without external dependencies.
4. **Keep helper packages in `_build/internal/`:** Helper packages used strictly by the build tool (e.g. `versioninc`, `dist`) belong in `_build/internal/<pkg>/` and must include unit tests.
5. **Include `./_build/internal/...` in build tool test commands:** When `_build` tests its own codebase in a `test` or `verify` pipe, pass `./_build/internal/...` alongside `./...`:
   ```go
   r.Cmd("id:test", "go", "test", "-run", "^TestUnit.*$", "./...", "./_build/internal/...").MustWait()
   ```
6. **Use `defer execllel.CatchAndExit()`:** Always defer `execllel.CatchAndExit()` in `main()` so task panics produce clean error messages and status codes without dumping stack traces.
7. **Use `MustWait()` / `MustWaitAll()`:** Prefer `MustWait()` over explicitly checking errors in pipe functions to maintain clean, declarative pipeline definitions.
