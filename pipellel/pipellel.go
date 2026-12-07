package pipellel

import (
	"context"

	"github.com/infinity6-ai/execllel/execllel"
)

type Runner struct {
}

type Options struct {
	ExecllelOptions execllel.Options
}

type Pipe struct {
}

func New(ctx context.Context, opts Options) *Runner {
	panic("implement it")
}

func (r *Runner) Register(id string, pipe func(ctx context.Context, runner *execllel.Runner)) *Pipe {
	panic("make it")
}

func (p *Pipe) Depend(pipes ...*Pipe) {
	panic("implement it")
}

func (r *Runner) Run(pipes ...*Pipe) error {
	panic("implement it") // block until finish
}

func (r *Runner) MustRun(pipes ...*Pipe) {
	panic("implement it")
}
