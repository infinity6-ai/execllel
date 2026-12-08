package main

import (
	"context"
	"fmt"
	"time"

	"github.com/infinity6-ai/execllel/_buildllel/internal/dist"
	"github.com/infinity6-ai/execllel/_buildllel/internal/versioninc"
	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/internal/errutil"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/infinity6-ai/execllel/pipellel/pipellelcmd"
	"github.com/infinity6-ai/execllel/version"
)

func main() {
	defer execllel.CatchAndExit()

	hub := pipellel.NewHub()

	// 1. Clean build artifacts and temporary files
	clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:clean", "sh", "-c", "rm -rf bin/ target/").MustWait()
	}).WithDesc("Remove build artifacts and temporary files")

	// 2. Tidy dependencies
	tidy := hub.PipeV("tidy", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:tidy", "go", "mod", "tidy").MustWait()
	}).WithDesc("Run go mod tidy to clean module dependencies")

	// Update alias for tidy
	hub.Pipes("update", tidy).WithDesc("Update and clean dependencies (alias for tidy)")

	// 3. Print project version (Go native function!)
	hub.PipeV("version", func(ctx context.Context, r *execllel.Runner) {
		fmt.Println(version.Version())
	}).WithDesc("Print current project version")

	// Increment version in version/version.go
	hub.PipeV("version-inc", func(ctx context.Context, r *execllel.Runner) {
		nextVer, err := versioninc.IncrementFile("version/version.go")
		if err != nil {
			panic(fmt.Errorf("failed to increment version: %w", err))
		}
		fmt.Println(nextVer)
	}).WithDesc("Increment the patch number in version/version.go")

	// Groups for organizing CLI subcommands
	testGroup := pipellel.NewGroup("test", "Testing pipelines")
	compileGroup := pipellel.NewGroup("compile", "Cross-compilation pipelines")

	// 4. Test subgroup: unit and manual test suites
	testUnit := hub.PipeV("test-unit", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:test-unit", "NO_COLOR=1", "go", "test", "-run", "^TestUnit.*$", "./...", "./_buildllel/internal/...").MustWait()
	}).WithGroup(testGroup).WithCmd("unit").WithDesc("Run unit test suite")

	testManual := hub.PipeV("test-manual", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:test-manual", "NO_COLOR=1", "go", "test", "-run", "^TestManual.*$", "./...").MustWait()
	}).WithGroup(testGroup).WithCmd("manual").WithDesc("Run manual test suite")

	// Parent test command: runs both unit and manual in parallel
	hub.Pipes("test", testUnit, testManual).WithDesc("Run full test suite (unit and manual)")

	// 5. Run linter (go vet)
	lint := hub.PipeV("lint", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:lint", "go", "vet", "./...", "./_buildllel", "./_buildllel/internal/...").MustWait()
	}).WithDesc("Run go vet static analysis")

	// 6. Verify: runs unit tests and linter in parallel
	verify := hub.Pipes("verify", testUnit, lint).WithDesc("Run unit tests and linter in parallel")

	// 7. Build local binary (depends on verify)
	build := hub.PipeV("build", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:build", "CGO_ENABLED=0", "go", "build", "-ldflags=-s -w", "-o", "target/bin/execllel", ".").MustWait()
	}).DependsOn(verify).WithDesc("Compile local execllel binary into target/bin/")

	// 8. Compile subgroup: cross-compilation targets
	linuxGroup := compileGroup.SubGroup("linux", "Linux cross-compilation targets")
	darwinGroup := compileGroup.SubGroup("darwin", "macOS cross-compilation targets")
	windowsGroup := compileGroup.SubGroup("windows", "Windows cross-compilation targets")

	compileLinuxAmd64 := hub.PipeV("compile-linux-amd64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-linux-amd64", "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64", "go", "build", "-ldflags=-s -w", "-o", "target/bin/execllel-linux-amd64", ".").MustWait()
	}).DependsOn(verify).WithGroup(linuxGroup).WithCmd("amd64").WithDesc("Compile Linux amd64 binary")

	compileLinuxArm64 := hub.PipeV("compile-linux-arm64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-linux-arm64", "CGO_ENABLED=0", "GOOS=linux", "GOARCH=arm64", "go", "build", "-ldflags=-s -w", "-o", "target/bin/execllel-linux-arm64", ".").MustWait()
	}).DependsOn(verify).WithGroup(linuxGroup).WithCmd("arm64").WithDesc("Compile Linux arm64 binary")

	hub.Pipes("compile-linux", compileLinuxAmd64, compileLinuxArm64).
		WithGroup(linuxGroup).WithCmd("all").WithDesc("Compile all Linux binaries in parallel")

	compileDarwinAmd64 := hub.PipeV("compile-darwin-amd64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-darwin-amd64", "CGO_ENABLED=0", "GOOS=darwin", "GOARCH=amd64", "go", "build", "-ldflags=-s -w", "-o", "target/bin/execllel-darwin-amd64", ".").MustWait()
	}).DependsOn(verify).WithGroup(darwinGroup).WithCmd("amd64").WithDesc("Compile macOS amd64 binary")

	compileDarwinArm64 := hub.PipeV("compile-darwin-arm64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-darwin-arm64", "CGO_ENABLED=0", "GOOS=darwin", "GOARCH=arm64", "go", "build", "-ldflags=-s -w", "-o", "target/bin/execllel-darwin-arm64", ".").MustWait()
	}).DependsOn(verify).WithGroup(darwinGroup).WithCmd("arm64").WithDesc("Compile macOS arm64 binary")

	hub.Pipes("compile-darwin", compileDarwinAmd64, compileDarwinArm64).
		WithGroup(darwinGroup).WithCmd("all").WithDesc("Compile all macOS binaries in parallel")

	compileWindowsAmd64 := hub.PipeV("compile-windows-amd64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-windows-amd64", "CGO_ENABLED=0", "GOOS=windows", "GOARCH=amd64", "go", "build", "-ldflags=-s -w", "-o", "target/bin/execllel-windows-amd64.exe", ".").MustWait()
	}).DependsOn(verify).WithGroup(windowsGroup).WithCmd("amd64").WithDesc("Compile Windows amd64 binary")

	hub.Pipes("compile-windows", compileWindowsAmd64).
		WithGroup(windowsGroup).WithCmd("all").WithDesc("Compile all Windows binaries")

	// Parent compile command: runs all cross-compilation targets in parallel
	compile := hub.Pipes("compile", compileLinuxAmd64, compileLinuxArm64, compileDarwinAmd64, compileDarwinArm64, compileWindowsAmd64).
		WithDesc("Cross-compile binaries for all platforms in parallel")

	// 9. Dist: package compiled binaries into target/dist/
	distPipe := hub.Pipe("dist", func(ctx context.Context, r *execllel.Runner) error {
		start := time.Now()
		cap := r.Capture()
		if cap != nil {
			cap.Started("dist")
		}

		binaries, err := dist.Build("target/bin", "target/dist")

		if cap != nil {
			if err == nil {
				if w, _, attachErr := cap.Attach("dist"); attachErr == nil {
					for _, b := range binaries {
						_, _ = fmt.Fprintf(w, "packaged %s.tar.gz (+ base64, sha256)\n", b)
					}
					cap.Done("dist")
					time.Sleep(10 * time.Millisecond)
				}
			}
			end := time.Now()
			exitCode := 0
			status := execpool.StatusCompleted
			if err != nil {
				exitCode = 1
				status = execpool.StatusFailed
			}
			cap.Completed(&execpool.CommandResult{
				Command:   &execpool.Command{ID: "dist"},
				Status:    status,
				ExitCode:  &exitCode,
				StartTime: &start,
				EndTime:   &end,
			})
		}
		return err
	}).DependsOn(compile).
		WithDesc("Package all cross-compiled binaries into target/dist/ (.tar.gz, .base64.txt, .sha256.txt)")

	// 10. Release operations
	releaseGroup := pipellel.NewGroup("release", "Git release operations")

	var notExists bool

	hub.PipeV("release-exists", func(ctx context.Context, r *execllel.Runner) {
		cmdArgs := []string{"id:release-exists", "bash", "_buildllel/internal/cmds.sh", "release_exists"}
		isNot := notExists
		if cmd := pipellelcmd.Command(ctx); cmd != nil {
			if n, err := cmd.Flags().GetBool("not"); err == nil && n {
				isNot = true
			}
		}
		if isNot {
			cmdArgs = append(cmdArgs, "--not")
		}
		r.Cmd(cmdArgs[0], cmdArgs[1:]...).MustWait()
	}).WithGroup(releaseGroup).WithCmd("exists").WithDesc("Check if Git release tag already exists")

	// Pre-flight check: validates clean git status, upstream tracking, and tag absence
	releaseCheck := hub.PipeV("release-check", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:release-check", "bash", "_buildllel/internal/cmds.sh", "release_check").MustWait()
	}).WithGroup(releaseGroup).WithCmd("check").WithDesc("Pre-flight check: verify clean status, synced upstream, tag does not exist")

	var pushLatest bool

	hub.PipeV("release-push", func(ctx context.Context, r *execllel.Runner) {
		cmdArgs := []string{"id:release-push", "bash", "_buildllel/internal/cmds.sh", "release_push"}
		isLatest := pushLatest
		if cmd := pipellelcmd.Command(ctx); cmd != nil {
			if l, err := cmd.Flags().GetBool("push-latest"); err == nil && l {
				isLatest = true
			}
		}
		if isLatest {
			cmdArgs = append(cmdArgs, "--push-latest")
		}
		r.Cmd(cmdArgs[0], cmdArgs[1:]...).MustWait()
	}).DependsOn(distPipe).WithGroup(releaseGroup).WithCmd("push").
		WithDesc("Publish distribution artifacts to orphaned gh-pages branch (edge by default)")

	// release-dist guarantees dist is only built AFTER release-check passes
	releaseDist := hub.Pipe("release-dist", func(ctx context.Context, r *execllel.Runner) error {
		return hub.Run(ctx, pipellel.Options{
			Target: "dist",
			Options: execllel.Options{
				PrefixedOutput: true,
			},
		})
	}).DependsOn(releaseCheck).WithGroup(releaseGroup).WithCmd("dist").
		WithDesc("Build release distribution artifacts after pre-flight check")

	// Create and push Git release tag
	releaseTag := hub.PipeV("release-tag", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:release-tag", "bash", "_buildllel/internal/cmds.sh", "release_tag").MustWait()
	}).DependsOn(releaseDist).WithGroup(releaseGroup).WithCmd("tag").
		WithDesc("Create and push Git release tag after pre-flight check and packaging")

	// Full release lifecycle: check -> verify -> compile -> dist -> tag -> push (edge + latest)
	hub.PipeV("release-do", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:release-push", "bash", "_buildllel/internal/cmds.sh", "release_push", "--push-latest").MustWait()
	}).DependsOn(releaseTag).WithGroup(releaseGroup).WithCmd("do").
		WithDesc("Full release lifecycle (check -> verify -> compile -> dist -> tag -> push latest)")

	// 11. All: complete build lifecycle (clean -> tidy -> verify -> build -> compile -> dist)
	hub.Pipes("all", clean, tidy, build, distPipe).WithDesc("Execute full build lifecycle (clean, tidy, verify, build, dist)")

	cmd := pipellelcmd.New(hub, pipellelcmd.Options{
		Use:   "buildllel",
		Short: "Execllel project build tool and task runner",
	})
	if existsCmd, _, err := cmd.Find([]string{"release", "exists"}); err == nil && existsCmd != nil {
		existsCmd.Flags().BoolVarP(&notExists, "not", "n", false, "Fail if the release tag already exists (succeed if it does not)")
	}
	if pushCmd, _, err := cmd.Find([]string{"release", "push"}); err == nil && pushCmd != nil {
		pushCmd.Flags().BoolVarP(&pushLatest, "push-latest", "l", false, "Also publish artifacts to the 'latest' release channel")
	}
	errutil.Check(cmd.Execute())
}
