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

	clean := hub.PipeV("clean", "Remove build artifacts", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:clean", "rm", "-rf", "target/").MustWait()
	})

	tidy := hub.PipeV("tidy", "Tidy Go module", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:tidy", "go", "mod", "tidy").MustWait()
	}).DependsOn(clean)

	verify := hub.PipeV("verify", "Run unit tests and linter", func(ctx context.Context, r *execllel.Runner) {
		test := r.Cmd("id:test", "go", "test", "-run", "^TestUnit.*$", "./...")
		lint := r.Cmd("id:lint", "go", "vet", "./...")
		execllel.MustWaitAll(test, lint)
	}).DependsOn(tidy)

	compile := hub.PipeV("compile", "Cross-compile binaries for Linux, Darwin, and Windows", func(ctx context.Context, r *execllel.Runner) {
		l := r.Cmd("id:build-linux", "GOOS=linux", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-linux-amd64", ".")
		d := r.Cmd("id:build-darwin", "GOOS=darwin", "GOARCH=arm64", "go", "build", "-o", "target/bin/execllel-darwin-arm64", ".")
		w := r.Cmd("id:build-windows", "GOOS=windows", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-windows-amd64.exe", ".")
		execllel.MustWaitAll(l, d, w)
	}).DependsOn(verify)

	pkg := hub.PipeV("package", "Inspect and package build artifacts", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:package", "ls", "-lh", "target/bin/").MustWait()
	}).DependsOn(compile)

	// Composite meta-pipeline: Pipe of Pipes!
	hub.Pipes("all", "Run full build, verification, and packaging", pkg)

	cmd := pipellelcmd.New(hub, pipellelcmd.Options{
		Use:   "builder",
		Short: "Project builder and task runner",
	})
	errutil.Check(cmd.Execute())
}
