# Execllel Go Project

This is an open-source Go project providing a library and CLI to execute processes (`exec`) in parallel (Go module: `github.com/infinity6-ai/execllel`).

## Testing Conventions

We use `github.com/stretchr/testify` for our testing assertions. When writing tests, prefer `require` over `assert` to ensure that tests fail immediately on the first assertion failure, preventing subsequent dependent assertions from running.

### Test Naming Pattern

All test functions should follow the pattern `Test[Type][Scenario]`. The `[Type]` segment categorizes the test based on its dependencies and execution environment:

-   **Unit**: Pure unit tests with no external dependencies.

Test file names should reflect the type of tests they contain, using the pattern `[testfilename]_[type]_test.go` (e.g. `[filename]_unit_test.go`).

### Explicit Scenario Sub-Tests

To achieve clear test isolation, direct IDE navigation to failing test data, and maintain code reusability, we employ an "Explicit Scenario Sub-Test" pattern instead of traditional table-driven tests. This approach ensures that when a test fails, the IDE can directly link to the specific data for that scenario. This pattern is specifically recommended when a test needs to cover multiple, similar scenarios that would traditionally be handled by a table-driven test. For simple, single-scenario tests, a straightforward `Test[Type][ScenarioName]` function without explicit `t.Run` calls or a `check` helper remains appropriate.

This pattern involves:
1.  A main `Test[Type][Scenario]` function.
2.  A local `check` helper function (often a closure) containing the common test logic and assertions.
3.  A `testScenario` struct (defined within the test function) to encapsulate all input and expected output data for a single test case.
4.  Explicit `t.Run` calls for each scenario, passing an instantiated `testScenario` struct directly to the `check` helper.

This allows the IDE to link directly to the line where the `testScenario` is instantiated upon a test failure, streamlining debugging.

**Example:**
```go
func TestUnitMyFunction(t *testing.T) {
    type testScenario struct {
        input  string
        want   string
        errMsg string // Example for expected error messages
    }

    check := func(t *testing.T, s testScenario) {
        t.Helper() // Mark as helper to ensure correct line reporting
        got := MyFunction(s.input)
        if s.errMsg != "" {
            require.Error(t, got)
            require.Contains(t, got.Error(), s.errMsg)
            return
        }
        require.NoError(t, got)
        require.Equal(t, s.want, got)
    }

    t.Run("Valid input returns expected output", func(t *testing.T) {
        check(t, testScenario{
            input: "hello",
            want:  "HELLO",
        })
    })

    t.Run("Empty input returns error", func(t *testing.T) {
        check(t, testScenario{
            input:  "",
            errMsg: "input cannot be empty",
        })
    })

    t.Run("Input with numbers is processed correctly", func(t *testing.T) {
        check(t, testScenario{
            input: "123world",
            want:  "123WORLD",
        })
    })
}
```

## Error Handling Conventions

Never ignore errors (e.g. `_ = err` or unhandled error returns), except in `defer ...Close()` cleanup calls. Use `must.Must(err)` or `must.Must1`/`must.Must2` when an error should immediately halt execution or when writing task/build scripts.

When handling and returning errors, every `err := ... if (err != nil) return err` must be encapsulated using `fmt.Errorf`. This ensures that errors provide more context as they propagate up the call stack, making debugging easier.

For example, instead of:
```go
if err != nil {
    return err
}
```

Use:
```go
if err != nil {
    return fmt.Errorf("failed to process data: %w", err)
}
```

For situations where a non-nil error should immediately halt execution, `must.Must` (or `execllel.Must`) provides a concise and consistent way to panic.

Instead of:
```go
if err != nil {
    panic(err)
}
```

Use:
```go
must.Must(err)
```

### Running Tests

To run unit tests:

```bash
./build.sh test
# or:
go test -timeout=30s -race -run '^TestUnit.*$' ./...
```

## Package & File Naming Conventions

### 1. Directory and Package Alignment
Every directory name must strictly match its Go package declaration (`package [name]`).
- Example: the directory `shs/shsos/` must declare `package shsos`.
- Example: the directory `shs/shsgit/` must declare `package shsgit`.
- Never mismatch directory names with package names.

### 2. File Naming Rule: `[module].go` or `[module]_[feature].go`
Each `.go` file (that is not `main.go`) must be named `[module].go` or `[module]_[feature].go`, where `[module]` matches the directory/package name:
- Single-file package: `capture/capture.go`
- Multi-file package: `capture/capture_color.go`, `execpool/execpool_skip_filter.go`, `shs/shsos/shsos_rm.go`
- Unit tests: `[module]_unit_test.go` or `[module]_[feature]_unit_test.go` (e.g. `capture_unit_test.go`, `shsos_unit_test.go`)

### 3. Avoid "Bags of Stuff" Files
Never bundle multiple distinct commands, utilities, or responsibilities into a single monolithic `.go` file exceeding 100 lines. Split them into clean, single-concern `[module]_[feature].go` files.

---

## Virtual Procs Architecture (`procs.Proc`)

Virtual programs (procs) run inside isolated OS child processes with physical PIDs and standard I/O redirection.

### 1. Minimalist Struct
`procs.Proc` is strictly defined as:
```go
type Proc struct {
    Name string
    Run  func() error
}
```
- **Zero parameters in `Run`**: Matches standard Go `func main()`.
- Tasks that require arguments or flags simply inspect `os.Args[1:]` or invoke `flag.Parse()`.
- Never introduce separate `Def`, `Main`, `MainV`, `RunV`, or `Aliases`. Keep `procs.Proc` as the single definition and runtime handle.

### 2. Functional Composition with `must`
Instead of adding void variants (`NewV`, `RunV`) to `procs`, compose using adapters in `must`:
- **`must.Void(fn func() error) func()`**: Converts an error-returning function into a void function that panics on error.
- **`must.Catch(fn func()) func() error`**: Converts a void function that uses `must.Must(...)` into an error-returning function by recovering any panic as an error.

Example:
```go
var Clean = procs.Register(&procs.Proc{
    Name: "shs/os/rm.llel",
    Run: must.Catch(func() {
        must.Must(os.RemoveAll("bin"))
    }),
})
```

### 3. Built-in Proc Methods
Every `*procs.Proc` automatically provides:
- **`proc.Name`**: String identifier (e.g. `"shs/os/rm.llel"`).
- **`proc.Cmd(r, args...)`**: Submits directly to `*execllel.Runner` with automatic `id:` extraction.
- **`proc.Command(args...)`**: Returns unsubmitted `execpool.Command`.
- **`proc.Exec()`**: Executes in-process directly.

---

## Shell Suite Conventions (`shs/*`)

Reusable, Go-native, cross-platform shell utilities belong under `shs/`:
- **`shs/shsos`**: Filesystem operations (`shsos_rm.go`, `shsos_mkdir.go`, `shsos_clean.go`, `shsos_touch.go`, `shsos_cp.go`, `shsos_mv.go`, `shsos_chmod.go`).
- **`shs/shsgit`**: Git automation (`shsgit_tag_exists.go`, `shsgit_porcelain_check.go`, `shsgit_upstream_check.go`).
- When importing individual tools, import subpackages directly (e.g. `import "github.com/infinity6-ai/execllel/shs/shsos"`). Avoid barrel re-exports of individual symbols.
- To register all `shs` virtual procs at once into `procs.DefaultRegistry()`, call `shs.Register()`.
- Virtual proc names use the `shs/[module]/[tool].llel` pattern (e.g. `"shs/os/rm.llel"`, `"shs/git/tag-exists.llel"`).

---

## Pipeline Execution & Error Flow Control

1. **Inspecting Errors Without Failing the Pool**:
   Use `res, err := r.Cmd(...).WaitResult()` or `res, err := r.Exec(...)` to branch on errors or non-zero exit codes without failing the runner or pool.
2. **Inverted Exit Assertions**:
   Use `.WithMustFail()` on commands or jobs that are expected to fail (succeeds if exit code != 0, fails if exit code == 0).
3. **Pipes and CLI Arguments**:
   Use `pipe.WithFlags(...)` and `pipe.WithArgs(&targetSlice, ...)` directly on pipeline definitions instead of reading flags or args from context keys.
