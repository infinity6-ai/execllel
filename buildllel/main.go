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

	// 3. Print project version (Go native function!)
	hub.PipeV("version", func(ctx context.Context, r *execllel.Runner) {
		fmt.Println(version.Version())
	}).WithDesc("Print current project version")

	// 4. Run unit test suite
	testUnit := hub.PipeV("test-unit", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:test-unit", "NO_COLOR=1", "go", "test", "-run", "^TestUnit.*$", "./...").MustWait()
	}).WithDesc("Run unit test suite")

	// 5. Run manual test suite
	testManual := hub.PipeV("test-manual", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:test-manual", "NO_COLOR=1", "go", "test", "-run", "^TestManual.*$", "./...").MustWait()
	}).WithDesc("Run manual test suite")

	// 6. Run linter (go vet)
	lint := hub.PipeV("lint", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:lint", "go", "vet", "./...").MustWait()
	}).WithDesc("Run go vet static analysis")

	// 7. Verify: runs unit tests and linter in parallel!
	verify := hub.Pipes("verify", testUnit, lint).WithDesc("Run unit tests and linter in parallel")

	// 8. Test: runs unit and manual tests in parallel!
	hub.Pipes("test", testUnit, testManual).WithDesc("Run full test suite (unit and manual)")

	// 9. Build local binary (depends on verify)
	build := hub.PipeV("build", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:build", "go", "build", "-o", "target/bin/execllel", ".").MustWait()
	}).DependsOn(verify).WithDesc("Compile local execllel binary into target/bin/")

	// 10. Multi-platform cross-compilation (depends on verify)
	hub.PipeV("compile-all", func(ctx context.Context, r *execllel.Runner) {
		l := r.Cmd("id:compile-linux", "GOOS=linux", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-linux-amd64", ".")
		d := r.Cmd("id:compile-darwin", "GOOS=darwin", "GOARCH=arm64", "go", "build", "-o", "target/bin/execllel-darwin-arm64", ".")
		w := r.Cmd("id:compile-windows", "GOOS=windows", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-windows-amd64.exe", ".")
		execllel.MustWaitAll(l, d, w)
	}).DependsOn(verify).WithDesc("Cross-compile binaries for Linux, macOS, and Windows in parallel")

	// 11. All: complete build lifecycle
	hub.Pipes("all", clean, tidy, build).WithDesc("Execute full build lifecycle (clean, tidy, verify, build)")

	cmd := pipellelcmd.New(hub, pipellelcmd.Options{
		Use:   "buildllel",
		Short: "Execllel project build tool and task runner",
	})
	errutil.Check(cmd.Execute())
}
