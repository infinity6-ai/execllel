package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
)

// PipelineConfig configures the build pipeline stages and options.
type PipelineConfig struct {
	MaxConcurrency int
	CleanCmd       []string
	TidyCmd        []string
	TestCmd        []string
	LintCmd        []string
	BuildLinuxCmd  []string
	BuildDarwinCmd []string
	BuildWinCmd    []string
	PackageCmd     []string
}

func defaultCmd(specified []string, fallback []string) []string {
	if len(specified) > 0 {
		return specified
	}
	return fallback
}

// RunBuild executes the build pipeline stages using execllel's Must methods.
// Any failure in a stage immediately panics, which is caught cleanly by execllel.CatchAndExit().
func RunBuild(ctx context.Context, cfg PipelineConfig) {
	if cfg.MaxConcurrency <= 0 {
		cfg.MaxConcurrency = 4
	}

	runner := execllel.Prefixed(ctx, execllel.Options{
		MaxConcurrency: cfg.MaxConcurrency,
		BeforeProcess: func(cmd *execpool.Command) error {
			fmt.Fprintf(os.Stderr, "%-20s * * started\n", cmd.ID)
			return nil
		},
		AfterProcess: func(res *execpool.CommandResult) (bool, error) {
			exitCode := -1
			if res.ExitCode != nil {
				exitCode = *res.ExitCode
			}
			var dur time.Duration
			if res.StartTime != nil && res.EndTime != nil {
				dur = res.EndTime.Sub(*res.StartTime)
			}
			fmt.Fprintf(os.Stderr, "%-20s * * completed (exit: %d, duration: %s)\n", res.Command.ID, exitCode, dur)
			return false, nil
		},
	})
	defer runner.Close()

	// --- Stage 1: Clean build artifacts ---
	cleanCmd := defaultCmd(cfg.CleanCmd, []string{"rm", "-rf", "target/"})
	runner.Push(execpool.Command{
		ID:  "clean",
		Cmd: cleanCmd,
	}).MustWait()

	// --- Stage 2: Tidy Go module ---
	tidyCmd := defaultCmd(cfg.TidyCmd, []string{"go", "mod", "tidy"})
	runner.Push(execpool.Command{
		ID:  "tidy",
		Cmd: tidyCmd,
	}).MustWait()

	// --- Stage 3: Verification (Tests & Lint in parallel) ---
	testCmd := defaultCmd(cfg.TestCmd, []string{"go", "test", "-run", "^TestUnit.*$", "./..."})
	lintCmd := defaultCmd(cfg.LintCmd, []string{"go", "vet", "./..."})

	testJob := runner.Push(execpool.Command{
		ID:  "test-unit",
		Cmd: testCmd,
	})
	lintJob := runner.Push(execpool.Command{
		ID:  "lint",
		Cmd: lintCmd,
	})
	execllel.MustWaitAll(testJob, lintJob)

	// --- Stage 4: Multi-platform Compilation (3 targets in parallel) ---
	buildLinuxCmd := defaultCmd(cfg.BuildLinuxCmd, []string{"go", "build", "-o", "target/bin/execllel-linux-amd64", "."})
	buildDarwinCmd := defaultCmd(cfg.BuildDarwinCmd, []string{"go", "build", "-o", "target/bin/execllel-darwin-arm64", "."})
	buildWinCmd := defaultCmd(cfg.BuildWinCmd, []string{"go", "build", "-o", "target/bin/execllel-windows-amd64.exe", "."})

	buildLinux := runner.Push(execpool.Command{
		ID:  "build-linux-amd64",
		Cmd: buildLinuxCmd,
		Env: append(os.Environ(), "GOOS=linux", "GOARCH=amd64"),
	})
	buildDarwin := runner.Push(execpool.Command{
		ID:  "build-darwin-arm64",
		Cmd: buildDarwinCmd,
		Env: append(os.Environ(), "GOOS=darwin", "GOARCH=arm64"),
	})
	buildWin := runner.Push(execpool.Command{
		ID:  "build-windows-amd64",
		Cmd: buildWinCmd,
		Env: append(os.Environ(), "GOOS=windows", "GOARCH=amd64"),
	})
	execllel.MustWaitAll(buildLinux, buildDarwin, buildWin)

	// --- Stage 5: Package / verify artifacts ---
	pkgCmd := defaultCmd(cfg.PackageCmd, []string{"ls", "-lh", "target/bin/"})
	runner.Push(execpool.Command{
		ID:  "package",
		Cmd: pkgCmd,
	}).MustWait()
}

func main() {
	// Recovers from any panic in MustWait/MustWaitAll, prints to stderr, and exits with process exit code.
	defer execllel.CatchAndExit()

	ctx := context.Background()
	cfg := PipelineConfig{
		MaxConcurrency: 4,
	}

	fmt.Println("==> Starting Execllel Programmatic Build Pipeline...")
	RunBuild(ctx, cfg)
	fmt.Println("==> Build pipeline completed successfully!")
}
