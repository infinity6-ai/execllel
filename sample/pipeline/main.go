package main

import (
	"context"
	"fmt"

	"github.com/infinity6-ai/execllel/execllel"
)

// RunBuild executes the build pipeline stages using execllel's PushCmd and Must methods.
// Any failure in a stage immediately panics, which is caught cleanly by execllel.CatchAndExit().
func RunBuild(ctx context.Context) {
	runner := execllel.Prefixed(ctx, execllel.Options{
		MaxConcurrency: 4,
	})
	defer runner.Close()

	// --- Stage 1: Clean build artifacts ---
	fmt.Println("==> [1/5] Cleaning target...")
	runner.PushCmd("id:clean", "rm", "-rf", "target/").MustWait()

	// --- Stage 2: Tidy Go module ---
	fmt.Println("==> [2/5] Tidying Go module...")
	runner.PushCmd("id:tidy", "go", "mod", "tidy").MustWait()

	// --- Stage 3: Verification (Tests & Lint in parallel) ---
	fmt.Println("==> [3/5] Running tests and linter in parallel...")
	testJob := runner.PushCmd("id:test", "go", "test", "-run", "^TestUnit.*$", "./...")
	lintJob := runner.PushCmd("id:lint", "go", "vet", "./...")
	execllel.MustWaitAll(testJob, lintJob)

	// --- Stage 4: Multi-platform Compilation (3 targets in parallel) ---
	// PushCmd supports inline environment variables (KEY=VAL) before the command!
	fmt.Println("==> [4/5] Cross-compiling binaries in parallel...")
	bLinux := runner.PushCmd("id:build-linux", "GOOS=linux", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-linux-amd64", ".")
	bDarwin := runner.PushCmd("id:build-darwin", "GOOS=darwin", "GOARCH=arm64", "go", "build", "-o", "target/bin/execllel-darwin-arm64", ".")
	bWin := runner.PushCmd("id:build-windows", "GOOS=windows", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-windows-amd64.exe", ".")
	execllel.MustWaitAll(bLinux, bDarwin, bWin)

	// --- Stage 5: Package / verify artifacts ---
	fmt.Println("==> [5/5] Inspecting build artifacts...")
	runner.PushCmd("id:package", "ls", "-lh", "target/bin/").MustWait()
}

func main() {
	// Recovers from any panic in MustWait/MustWaitAll, prints to stderr, and exits with process exit code.
	defer execllel.CatchAndExit()

	fmt.Println("==> Starting Execllel Programmatic Build Pipeline...")
	RunBuild(context.Background())
	fmt.Println("==> Build pipeline completed successfully!")
}
