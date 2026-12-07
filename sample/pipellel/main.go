package main

import (
	"context"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/internal/errutil"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/infinity6-ai/execllel/pipellel/pipellelcmd"
)

func main() {
	defer execllel.CatchAndExit()

	hub := pipellel.NewHub()

	clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:clean", "rm", "-rf", "target/").MustWait()
	}).WithDesc("Remove build artifacts")

	tidy := hub.PipeV("tidy", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:tidy", "go", "mod", "tidy").MustWait()
	}).DependsOn(clean).WithDesc("Tidy Go module")

	verify := hub.PipeV("verify", func(ctx context.Context, r *execllel.Runner) {
		test := r.Cmd("id:test", "go", "test", "-run", "^TestUnit.*$", "./...")
		lint := r.Cmd("id:lint", "go", "vet", "./...")
		execllel.MustWaitAll(test, lint)
	}).DependsOn(tidy).WithDesc("Run unit tests and linter")

	compile := hub.PipeV("compile", func(ctx context.Context, r *execllel.Runner) {
		l := r.Cmd("id:build-linux", "GOOS=linux", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-linux-amd64", ".")
		d := r.Cmd("id:build-darwin", "GOOS=darwin", "GOARCH=arm64", "go", "build", "-o", "target/bin/execllel-darwin-arm64", ".")
		w := r.Cmd("id:build-windows", "GOOS=windows", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-windows-amd64.exe", ".")
		execllel.MustWaitAll(l, d, w)
	}).DependsOn(verify).WithDesc("Cross-compile binaries for Linux, Darwin, and Windows")

	pkg := hub.PipeV("package", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:package", "ls", "-lh", "target/bin/").MustWait()
	}).DependsOn(compile).WithDesc("Inspect and package build artifacts")

	// Composite meta-pipeline: Pipe of Pipes!
	hub.Pipes("all", pkg).WithDesc("Run full build, verification, and packaging")

	cmd := pipellelcmd.New(hub, pipellelcmd.Options{
		Use:   "builder",
		Short: "Project builder and task runner",
	})
	errutil.Check(cmd.Execute())
}
