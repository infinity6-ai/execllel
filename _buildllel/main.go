package main

import (
	"context"
	"fmt"

	"github.com/infinity6-ai/execllel/execllel"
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

	// Groups for organizing CLI subcommands
	testGroup := pipellel.NewGroup("test", "Testing pipelines")
	compileGroup := pipellel.NewGroup("compile", "Cross-compilation pipelines")

	// 4. Test subgroup: unit and manual test suites
	testUnit := hub.PipeV("test-unit", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:test-unit", "NO_COLOR=1", "go", "test", "-run", "^TestUnit.*$", "./...").MustWait()
	}).WithGroup(testGroup).WithCmd("unit").WithDesc("Run unit test suite")

	testManual := hub.PipeV("test-manual", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:test-manual", "NO_COLOR=1", "go", "test", "-run", "^TestManual.*$", "./...").MustWait()
	}).WithGroup(testGroup).WithCmd("manual").WithDesc("Run manual test suite")

	// Parent test command: runs both unit and manual in parallel
	hub.Pipes("test", testUnit, testManual).WithDesc("Run full test suite (unit and manual)")

	// 5. Run linter (go vet)
	lint := hub.PipeV("lint", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:lint", "go", "vet", "./...").MustWait()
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
	hub.Pipes("compile", compileLinuxAmd64, compileLinuxArm64, compileDarwinAmd64, compileDarwinArm64, compileWindowsAmd64).
		WithDesc("Cross-compile binaries for all platforms in parallel")

	// 9. Release operations
	releaseGroup := pipellel.NewGroup("release", "Git release operations")

	hub.PipeV("release-exists", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("bash", "_buildllel/internal/cmds.sh", "release_exists").MustWait()
	}).WithGroup(releaseGroup).WithCmd("exists").WithDesc("Check if Git release tag already exists")

	hub.PipeV("release-do", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("bash", "_buildllel/internal/cmds.sh", "release").MustWait()
	}).DependsOn(verify).WithGroup(releaseGroup).WithCmd("do").WithDesc("Tag and push Git release after verification")

	// 10. All: complete build lifecycle (clean -> tidy -> verify -> build)
	hub.Pipes("all", clean, tidy, build).WithDesc("Execute full build lifecycle (clean, tidy, verify, build)")

	cmd := pipellelcmd.New(hub, pipellelcmd.Options{
		Use:   "buildllel",
		Short: "Execllel project build tool and task runner",
	})
	errutil.Check(cmd.Execute())
}
