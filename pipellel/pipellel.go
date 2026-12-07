package pipellel

import (
	"context"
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
	Name        string
	Description string
	Run         RunFunc
	Deps        []string
}

// Pipe is an alias for Node representing a pipeline target in the DAG.
type Pipe = Node

// Pipeline is an alias for Node representing a pipeline target in the DAG.
type Pipeline = Node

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
	hub      *Hub
	opts     execllel.Options
	done     map[string]chan struct{}
	errs     map[string]error
	mu       sync.Mutex
	failFast bool
	failed   bool
}

func (e *executeDAG) runNode(ctx context.Context, name string) error {
	e.mu.Lock()
	if e.failFast && e.failed {
		e.mu.Unlock()
		return fmt.Errorf("pipeline aborted due to earlier failure")
	}
	ch, exists := e.done[name]
	if !exists {
		ch = make(chan struct{})
		e.done[name] = ch
		e.mu.Unlock()

		node, ok := e.hub.Get(name)
		if !ok {
			e.mu.Lock()
			e.errs[name] = fmt.Errorf("unknown pipeline: %s", name)
			e.failed = true
			e.mu.Unlock()
			close(ch)
			return e.errs[name]
		}

		// Wait for all dependencies concurrently
		if len(node.Deps) > 0 {
			var wg sync.WaitGroup
			var depErr error
			var depErrMu sync.Mutex

			for _, dep := range node.Deps {
				wg.Add(1)
				go func(d string) {
					defer wg.Done()
					if err := e.runNode(ctx, d); err != nil {
						depErrMu.Lock()
						if depErr == nil {
							depErr = err
						}
						depErrMu.Unlock()
					}
				}(dep)
			}
			wg.Wait()

			if depErr != nil {
				e.mu.Lock()
				e.errs[name] = fmt.Errorf("dependency failed for %s: %w", name, depErr)
				e.failed = true
				e.mu.Unlock()
				close(ch)
				return e.errs[name]
			}
		}

		// Run node logic
		var runErr error
		if node.Run != nil {
			runner := execllel.New(ctx, e.opts)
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

// Run executes the specified target and its dependencies.
func (h *Hub) Run(ctx context.Context, target string, opts execllel.Options, failFast bool) error {
	dag := &executeDAG{
		hub:      h,
		opts:     opts,
		done:     make(map[string]chan struct{}),
		errs:     make(map[string]error),
		failFast: failFast,
	}
	return dag.runNode(ctx, target)
}
