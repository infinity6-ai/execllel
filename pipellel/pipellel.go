package pipellel

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/infinity6-ai/execllel/execllel"
)

// RunFunc defines the execution logic for a pipeline returning an error.
type RunFunc func(ctx context.Context, r *execllel.Runner) error

// RunFuncV defines the execution logic for a void pipeline without returning an error.
// Any panic (such as from Must methods) is automatically recovered and treated as an error.
type RunFuncV func(ctx context.Context, r *execllel.Runner)

// Pipe represents a single pipeline target in the DAG.
type Pipe struct {
	hub         *Hub
	Name        string
	Description string
	Group       string
	GroupDesc   string
	Run         RunFunc
	Deps        []string
}

// Options configures DAG execution in pipellel.
// It embeds execllel.Options, inheriting all concurrency, stream, logging, and environment settings.
type Options struct {
	execllel.Options

	// Target specifies the pipeline target to execute.
	Target string

	// FailFast aborts scheduling of unstarted pipelines as soon as any pipeline fails.
	// In-flight/running pipelines are allowed to complete naturally.
	FailFast bool

	// SkipDeps executes only the target pipeline without running its prerequisite dependencies.
	SkipDeps bool
}

// Hub returns the Hub this pipe belongs to, if any.
func (p *Pipe) Hub() *Hub {
	return p.hub
}

// Execute runs this pipeline target and its prerequisite dependencies.
func (p *Pipe) Execute(ctx context.Context, opts ...Options) error {
	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	opt.Target = p.Name
	if p.hub != nil {
		return p.hub.Run(ctx, opt)
	}
	return fmt.Errorf("pipe %s is not attached to a hub", p.Name)
}

// DependsOn adds prerequisite dependencies using direct *Pipe pointer references.
func (p *Pipe) DependsOn(deps ...*Pipe) *Pipe {
	for _, dep := range deps {
		if dep != nil {
			p.Deps = append(p.Deps, dep.Name)
		}
	}
	return p
}

// WithDesc sets an optional custom description on the pipeline and returns the pipe for chaining.
func (p *Pipe) WithDesc(desc string) *Pipe {
	p.Description = desc
	return p
}

// WithGroup assigns the pipeline to a command subgroup with an optional description.
func (p *Pipe) WithGroup(group, desc string) *Pipe {
	p.Group = group
	p.GroupDesc = desc
	return p
}

// Hub manages a registry of DAG pipelines and their execution.
type Hub struct {
	mu    sync.RWMutex
	pipes map[string]*Pipe
}

// NewHub creates a new pipeline registry.
func NewHub() *Hub {
	return &Hub{
		pipes: make(map[string]*Pipe),
	}
}

// Pipe registers a new pipeline in the DAG with description defaulting to name.
func (h *Hub) Pipe(name string, run RunFunc) *Pipe {
	h.mu.Lock()
	defer h.mu.Unlock()

	p := &Pipe{
		hub:         h,
		Name:        name,
		Description: name,
		Run:         run,
	}
	h.pipes[name] = p
	return p
}

// PipeV registers a new void pipeline in the DAG with description defaulting to name.
// It allows writing pipeline logic using Must methods without explicit return statements.
// Any panic during execution is caught and treated as a pipeline error.
func (h *Hub) PipeV(name string, run RunFuncV) *Pipe {
	if run == nil {
		return h.Pipe(name, nil)
	}
	return h.Pipe(name, func(ctx context.Context, r *execllel.Runner) (err error) {
		defer func() {
			if rec := recover(); rec != nil {
				if e, ok := rec.(error); ok {
					err = e
				} else {
					err = fmt.Errorf("pipeline panic: %v", rec)
				}
			}
		}()
		run(ctx, r)
		return nil
	})
}

// Pipes registers a composite meta-pipeline in the DAG that orchestrates prerequisite pipes without an execution body.
func (h *Hub) Pipes(name string, deps ...*Pipe) *Pipe {
	return h.Pipe(name, nil).DependsOn(deps...)
}

// All returns a list of all registered pipes in the Hub.
func (h *Hub) All() []*Pipe {
	h.mu.RLock()
	defer h.mu.RUnlock()
	list := make([]*Pipe, 0, len(h.pipes))
	for _, p := range h.pipes {
		list = append(list, p)
	}
	return list
}

// Get retrieves a specific pipe by name.
func (h *Hub) Get(name string) (*Pipe, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	p, ok := h.pipes[name]
	return p, ok
}

// executeDAG manages the concurrent execution of pipelines while respecting dependencies.
type executeDAG struct {
	hub    *Hub
	opts   Options
	done   map[string]chan struct{}
	errs   map[string]error
	mu     sync.Mutex
	failed bool
}

func (e *executeDAG) runPipe(ctx context.Context, name string) error {
	e.mu.Lock()
	if e.opts.FailFast && e.failed {
		e.mu.Unlock()
		return fmt.Errorf("pipeline %s skipped: aborted due to earlier failure", name)
	}
	ch, exists := e.done[name]
	if !exists {
		ch = make(chan struct{})
		e.done[name] = ch
		e.mu.Unlock()

		pipe, ok := e.hub.Get(name)
		if !ok {
			e.mu.Lock()
			err := fmt.Errorf("unknown pipeline: %s", name)
			e.errs[name] = err
			e.failed = true
			e.mu.Unlock()
			close(ch)
			return err
		}

		// Wait for all dependencies concurrently
		shouldRunDeps := len(pipe.Deps) > 0 && (!e.opts.SkipDeps || pipe.Run == nil)
		if shouldRunDeps {
			var wg sync.WaitGroup
			var depErrs []error
			var depMu sync.Mutex

			for _, dep := range pipe.Deps {
				wg.Add(1)
				go func(d string) {
					defer wg.Done()
					if err := e.runPipe(ctx, d); err != nil {
						depMu.Lock()
						depErrs = append(depErrs, err)
						depMu.Unlock()
					}
				}(dep)
			}
			wg.Wait()

			if len(depErrs) > 0 {
				e.mu.Lock()
				err := fmt.Errorf("dependency failed for %s: %w", name, errors.Join(depErrs...))
				e.errs[name] = err
				e.failed = true
				e.mu.Unlock()
				close(ch)
				return err
			}
		}

		// Check FailFast before starting this pipeline's execution
		e.mu.Lock()
		if e.opts.FailFast && e.failed {
			err := fmt.Errorf("pipeline %s skipped: aborted due to earlier failure", name)
			e.errs[name] = err
			e.mu.Unlock()
			close(ch)
			return err
		}
		e.mu.Unlock()

		// Run pipe logic: once started, a running pipe is NEVER stopped!
		var runErr error
		if pipe.Run != nil {
			runner := execllel.New(ctx, e.opts.Options)
			runErr = pipe.Run(ctx, runner)
			_ = runner.Close() // Ensure streams are flushed
		}

		e.mu.Lock()
		if runErr != nil {
			e.errs[name] = fmt.Errorf("pipeline %s failed: %w", name, runErr)
			e.failed = true
		}
		e.mu.Unlock()
		close(ch)
		return runErr
	}
	e.mu.Unlock()

	// Wait if already running
	select {
	case <-ch:
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.errs[name]
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run executes the DAG target specified in opts.
func (h *Hub) Run(ctx context.Context, opts Options) error {
	if opts.Target == "" {
		return fmt.Errorf("target pipeline is required in Options")
	}
	dag := &executeDAG{
		hub:  h,
		opts: opts,
		done: make(map[string]chan struct{}),
		errs: make(map[string]error),
	}
	return dag.runPipe(ctx, opts.Target)
}
