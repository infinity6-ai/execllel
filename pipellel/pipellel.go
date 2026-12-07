package pipellel

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/infinity6-ai/execllel/execllel"
)

// RunFunc defines the execution logic for a pipeline node returning an error.
type RunFunc func(ctx context.Context, r *execllel.Runner) error

// RunFuncV defines the execution logic for a void pipeline node without returning an error.
// Any panic (such as from Must methods) is automatically recovered and treated as an error.
type RunFuncV func(ctx context.Context, r *execllel.Runner)

// Node represents a single target in the DAG.
type Node struct {
	hub         *Hub
	Name        string
	Description string
	Run         RunFunc
	Deps        []string
}

// Pipe is an alias for Node representing a pipeline target in the DAG.
type Pipe = Node

// Pipeline is an alias for Node representing a pipeline target in the DAG.
type Pipeline = Node

// Options configures DAG execution in pipellel.
// It embeds execllel.Options, inheriting all concurrency, stream, logging, and environment settings.
type Options struct {
	execllel.Options

	// Target specifies the pipeline target to execute.
	Target string

	// FailFast aborts scheduling of unstarted pipelines as soon as any pipeline fails.
	// In-flight/running pipelines are allowed to complete naturally.
	FailFast bool
}

// Hub returns the Hub this node belongs to, if any.
func (n *Node) Hub() *Hub {
	return n.hub
}

// Execute runs this pipeline node and its prerequisite dependencies.
func (n *Node) Execute(ctx context.Context, opts ...Options) error {
	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	opt.Target = n.Name
	if n.hub != nil {
		return n.hub.Run(ctx, opt)
	}
	return fmt.Errorf("node %s is not attached to a hub", n.Name)
}

// DependsOn adds prerequisite dependencies using direct *Node pointer references.
func (n *Node) DependsOn(deps ...*Node) *Node {
	for _, dep := range deps {
		if dep != nil {
			n.Deps = append(n.Deps, dep.Name)
		}
	}
	return n
}

// DependsOnNames adds prerequisite dependencies by their pipeline string names.
func (n *Node) DependsOnNames(names ...string) *Node {
	for _, name := range names {
		if name != "" {
			n.Deps = append(n.Deps, name)
		}
	}
	return n
}

// Hub manages a registry of DAG nodes and their execution.
type Hub struct {
	mu    sync.RWMutex
	nodes map[string]*Node
}

// NewHub creates a new pipeline registry.
func NewHub() *Hub {
	return &Hub{
		nodes: make(map[string]*Node),
	}
}

// Pipe registers a new pipeline node in the DAG.
func (h *Hub) Pipe(name, desc string, run RunFunc) *Node {
	h.mu.Lock()
	defer h.mu.Unlock()

	n := &Node{
		hub:         h,
		Name:        name,
		Description: desc,
		Run:         run,
	}
	h.nodes[name] = n
	return n
}

// PipeV registers a new void pipeline node in the DAG.
// It allows writing pipeline logic using Must methods without explicit return statements.
// Any panic during execution is caught and treated as a pipeline error.
func (h *Hub) PipeV(name, desc string, run RunFuncV) *Node {
	return h.Pipe(name, desc, func(ctx context.Context, r *execllel.Runner) (err error) {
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

// Nodes returns a list of all registered nodes.
func (h *Hub) Nodes() []*Node {
	h.mu.RLock()
	defer h.mu.RUnlock()
	list := make([]*Node, 0, len(h.nodes))
	for _, n := range h.nodes {
		list = append(list, n)
	}
	return list
}

// Get Node retrieves a specific node by name.
func (h *Hub) Get(name string) (*Node, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	n, ok := h.nodes[name]
	return n, ok
}

// executeDAG manages the concurrent execution of nodes while respecting dependencies.
type executeDAG struct {
	hub    *Hub
	opts   Options
	done   map[string]chan struct{}
	errs   map[string]error
	mu     sync.Mutex
	failed bool
}

func (e *executeDAG) runNode(ctx context.Context, name string) error {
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

		node, ok := e.hub.Get(name)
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
		if len(node.Deps) > 0 {
			var wg sync.WaitGroup
			var depErrs []error
			var depMu sync.Mutex

			for _, dep := range node.Deps {
				wg.Add(1)
				go func(d string) {
					defer wg.Done()
					if err := e.runNode(ctx, d); err != nil {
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

		// Run node logic: once started, a running pipe is NEVER stopped!
		var runErr error
		if node.Run != nil {
			runner := execllel.New(ctx, e.opts.Options)
			runErr = node.Run(ctx, runner)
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
	return dag.runNode(ctx, opts.Target)
}
