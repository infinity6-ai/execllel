package main

import (
	"context"
	"fmt"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
)

// RunBuild executes the build pipeline stages using execllel's PushCmd, Push, and Must methods.
// Any failure in a stage immediately panics, which is caught cleanly by execllel.CatchAndExit().
func RunBuild(ctx context.Context) {
	runner := execllel.Prefixed(ctx, execllel.Options{
		MaxConcurrency: 4,
	})
	defer runner.Close()

	// --- Stage 1: Clean build artifacts ---
	fmt.Println("==> [1/5] Cleaning target...")
	runner.PushCmd("rm", "-rf", "target/").MustWait()

	// --- Stage 2: Tidy Go module ---
	fmt.Println("==> [2/5] Tidying Go module...")
	runner.PushCmd("go", "mod", "tidy").MustWait()

	// --- Stage 3: Verification (Tests & Lint in parallel) ---
	fmt.Println("==> [3/5] Running tests and linter in parallel...")
	testJob := runner.PushCmd("go", "test", "-run", "^TestUnit.*$", "./...")
	lintJob := runner.PushCmd("go", "vet", "./...")
	execllel.MustWaitAll(testJob, lintJob)

	// --- Stage 4: Multi-platform Compilation (3 targets in parallel) ---
	// Note: Push is used here instead of PushCmd to pass custom platform Env.
	// execpool inherits os.Environ() by default, so we only need to specify target GOOS/GOARCH.
	fmt.Println("==> [4/5] Cross-compiling binaries in parallel...")
	buildLinux := runner.Push(execpool.Command{
		ID:  "build-linux-amd64",
		Cmd: []string{"go", "build", "-o", "target/bin/execllel-linux-amd64", "."},
		Env: []string{"GOOS=linux", "GOARCH=amd64"},
	})
	buildDarwin := runner.Push(execpool.Command{
		ID:  "build-darwin-arm64",
		Cmd: []string{"go", "build", "-o", "target/bin/execllel-darwin-arm64", "."},
		Env: []string{"GOOS=darwin", "GOARCH=arm64"},
	})
	buildWin := runner.Push(execpool.Command{
		ID:  "build-windows-amd64",
		Cmd: []string{"go", "build", "-o", "target/bin/execllel-windows-amd64.exe", "."},
		Env: []string{"GOOS=windows", "GOARCH=amd64"},
	})
	execllel.MustWaitAll(buildLinux, buildDarwin, buildWin)

	// --- Stage 5: Package / verify artifacts ---
	fmt.Println("==> [5/5] Inspecting build artifacts...")
	runner.PushCmd("ls", "-lh", "target/bin/").MustWait()
}

func main() {
	// Recovers from any panic in MustWait/MustWaitAll, prints to stderr, and exits with process exit code.
	defer execllel.CatchAndExit()

	fmt.Println("==> Starting Execllel Programmatic Build Pipeline...")
	RunBuild(context.Background())
	fmt.Println("==> Build pipeline completed successfully!")
}
