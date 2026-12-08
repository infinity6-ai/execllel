package plannedllel

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procpool"
)

// ErrSkip can be returned by BeforeProcess to cleanly skip command execution without treating it as an error.
var ErrSkip = errors.New("skip command")

// Command pairs an execpool.Command with its DAG execution dependencies and error handling policy.
type Command struct {
	Command      execpool.Command `json:"command"`
	Dependencies []string         `json:"dependencies,omitempty"`
	IgnoreError  bool             `json:"ignore_error,omitempty"`
}

// Plan defines a batch of planned commands with DAG dependencies, concurrency, and environment settings.
type Plan struct {
	Name           string                                                `json:"name,omitempty"`
	ProcPool       *procpool.Pool                                        `json:"-"`
	MaxConcurrency int                                                   `json:"max_concurrency,omitempty"`
	BaseDir        string                                                `json:"base_dir,omitempty"`
	Env            []string                                              `json:"env,omitempty"`
	BeforeProcess  func(cmd *Command) error                              `json:"-"`
	AfterProcess   func(res *Result) (ignoreOriginalErr bool, err error) `json:"-"`
	Commands       []Command                                             `json:"commands"`

	// Results is populated upon return of Run().
	Results []Result `json:"results,omitempty"`
}

// Result captures the outcome of a planned command execution.
type Result struct {
	Command   *Command                `json:"command"`
	IsSkipped bool                    `json:"is_skipped"`
	Result    *execpool.CommandResult `json:"result,omitempty"`
}

// Run executes the plan to completion, blocking until all tasks finish or are cancelled.
// It populates plan.Results and returns the first encountered unignored execution or DAG error.
func Run(ctx context.Context, plan *Plan) error {
	if len(plan.Commands) == 0 {
		plan.Results = []Result{}
		return nil
	}

	dag, err := ResolveDAG(plan.Commands)
	if err != nil {
		return fmt.Errorf("failed to resolve plan DAG: %w", err)
	}

	// Apply Plan-level BaseDir and Env defaults to commands where omitted
	for i := range plan.Commands {
		cmd := &plan.Commands[i]
		if cmd.Command.Dir == "" && plan.BaseDir != "" {
			cmd.Command.Dir = plan.BaseDir
		}
		if len(plan.Env) > 0 {
			cmd.Command.Env = append(append([]string{}, plan.Env...), cmd.Command.Env...)
		}
	}

	plan.Results = make([]Result, len(plan.Commands))
	for i := range plan.Commands {
		plan.Results[i] = Result{
			Command: &plan.Commands[i],
		}
	}

	var pp *procpool.Pool
	if plan.ProcPool != nil {
		pp = plan.ProcPool
	} else if plan.MaxConcurrency != 0 {
		pp = procpool.New(plan.MaxConcurrency)
	}

	pool := execpool.New(ctx, execpool.Options{
		ProcPool: pp,
	})
	defer func() { _ = pool.Close() }()

	doneChans := make(map[string]chan struct{}, len(dag.Nodes))
	nodeResults := make(map[string]*Result, len(dag.Nodes))
	nodeIgnored := make(map[string]bool, len(dag.Nodes))
	var stateMu sync.Mutex

	for _, node := range dag.Nodes {
		doneChans[node.ID] = make(chan struct{})
		nodeResults[node.ID] = &plan.Results[node.Index]
	}

	var (
		firstErr error
		errOnce  sync.Once
		wg       sync.WaitGroup
	)

	recordError := func(e error) {
		if e == nil {
			return
		}
		errOnce.Do(func() {
			firstErr = e
		})
	}

	for _, node := range dag.Nodes {
		wg.Add(1)
		go func(n *Node) {
			defer wg.Done()
			defer close(doneChans[n.ID])

			res := nodeResults[n.ID]

			// Step 1: Wait for all dependencies to finish
			var depFailed bool
			for _, depID := range n.Dependencies {
				select {
				case <-ctx.Done():
					res.IsSkipped = true
					return
				case <-doneChans[depID]:
					stateMu.Lock()
					depRes := nodeResults[depID]
					depNode := dag.NodeByID[depID]
					isIgnored := nodeIgnored[depID] || depNode.Command.IgnoreError
					stateMu.Unlock()

					if depRes.IsSkipped {
						depFailed = true
					} else if depRes.Result != nil && depRes.Result.Status != execpool.StatusCompleted && !isIgnored {
						depFailed = true
					}
				}
			}

			if depFailed {
				res.IsSkipped = true
				if plan.AfterProcess != nil {
					if _, afterErr := plan.AfterProcess(res); afterErr != nil {
						recordError(afterErr)
					}
				}
				return
			}

			// Step 2: Context cancellation check before launching
			if ctx.Err() != nil {
				res.IsSkipped = true
				return
			}

			// Step 3: BeforeProcess hook
			if plan.BeforeProcess != nil {
				if beforeErr := plan.BeforeProcess(n.Command); beforeErr != nil {
					if errors.Is(beforeErr, ErrSkip) {
						res.IsSkipped = true
						if plan.AfterProcess != nil {
							if _, afterErr := plan.AfterProcess(res); afterErr != nil {
								recordError(afterErr)
							}
						}
						return
					}

					hookErr := fmt.Errorf("before process hook failed for command %s: %w", n.ID, beforeErr)
					res.IsSkipped = false
					res.Result = &execpool.CommandResult{
						Command:    &n.Command.Command,
						Status:     execpool.StatusFailed,
						ErrMessage: hookErr.Error(),
					}

					var ignoreOrig bool
					var afterErr error
					if plan.AfterProcess != nil {
						ignoreOrig, afterErr = plan.AfterProcess(res)
						if afterErr != nil {
							hookErr = fmt.Errorf("%w; after process hook failed: %w", hookErr, afterErr)
							res.Result.ErrMessage = hookErr.Error()
						}
					}

					stateMu.Lock()
					nodeIgnored[n.ID] = ignoreOrig || n.Command.IgnoreError
					stateMu.Unlock()

					if afterErr != nil {
						recordError(hookErr)
					} else if !ignoreOrig && !n.Command.IgnoreError {
						recordError(hookErr)
					}
					return
				}
			}

			// Step 4: Dispatch command to underlying execpool execution pool
			job := pool.Push(n.Command.Command)
			waitErr := job.Wait()
			cmdRes, _ := job.Result()
			res.IsSkipped = false
			res.Result = cmdRes

			// Step 5: AfterProcess hook
			var ignoreOrig bool
			var afterErr error
			if plan.AfterProcess != nil {
				ignoreOrig, afterErr = plan.AfterProcess(res)
				if afterErr != nil {
					hookErr := fmt.Errorf("after process hook failed for command %s: %w", n.ID, afterErr)
					res.Result.Status = execpool.StatusFailed
					if waitErr != nil && !ignoreOrig {
						waitErr = fmt.Errorf("%w; %w", waitErr, hookErr)
					} else {
						waitErr = hookErr
					}
					res.Result.ErrMessage = waitErr.Error()
				}
			}

			stateMu.Lock()
			nodeIgnored[n.ID] = ignoreOrig || n.Command.IgnoreError
			stateMu.Unlock()

			if afterErr != nil {
				recordError(waitErr)
			} else if waitErr != nil && !ignoreOrig && !n.Command.IgnoreError {
				recordError(waitErr)
			}
		}(node)
	}

	wg.Wait()
	return firstErr
}

// MustRun executes the plan to completion, blocking until all tasks finish or are cancelled.
// If an unignored execution or DAG error occurs, MustRun panics with that error.
func MustRun(ctx context.Context, plan *Plan) {
	must.Must(Run(ctx, plan))
}

