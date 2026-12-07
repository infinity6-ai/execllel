package main

import (
	"context"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/infinity6-ai/execllel/pipellel/pipellelcmd"
)

func main() {
	hub := pipellel.NewHub()

	clean := hub.Pipe("clean", "Remove build artifacts", func(ctx context.Context, r *execllel.Runner) error {
		r.Cmd("id:clean", "rm", "-rf", "target/").MustWait()
		return nil
	})

	tidy := hub.Pipe("tidy", "Tidy Go module", func(ctx context.Context, r *execllel.Runner) error {
		r.Cmd("id:tidy", "go", "mod", "tidy").MustWait()
		return nil
	}).DependsOn(clean)

	verify := hub.Pipe("verify", "Run unit tests and linter", func(ctx context.Context, r *execllel.Runner) error {
		test := r.Cmd("id:test", "go", "test", "-run", "^TestUnit.*$", "./...")
		lint := r.Cmd("id:lint", "go", "vet", "./...")
		return execllel.WaitAll(test, lint)
	}).DependsOn(tidy)

	compile := hub.Pipe("compile", "Cross-compile binaries for Linux, Darwin, and Windows", func(ctx context.Context, r *execllel.Runner) error {
		l := r.Cmd("id:build-linux", "GOOS=linux", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-linux-amd64", ".")
		d := r.Cmd("id:build-darwin", "GOOS=darwin", "GOARCH=arm64", "go", "build", "-o", "target/bin/execllel-darwin-arm64", ".")
		w := r.Cmd("id:build-windows", "GOOS=windows", "GOARCH=amd64", "go", "build", "-o", "target/bin/execllel-windows-amd64.exe", ".")
		return execllel.WaitAll(l, d, w)
	}).DependsOn(verify)

	hub.Pipe("package", "Inspect and package build artifacts", func(ctx context.Context, r *execllel.Runner) error {
		r.Cmd("id:package", "ls", "-lh", "target/bin/").MustWait()
		return nil
	}).DependsOn(compile)

	cmd := pipellelcmd.New(hub, pipellelcmd.Options{
		Use:   "builder",
		Short: "Project builder and task runner",
	})
	_ = cmd.Execute()
}
