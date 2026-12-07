package execllel

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/infinity6-ai/execllel/capture"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/internal/errutil"
)

// Options configures the high-level Runner.
type Options struct {
	// MaxConcurrency limits simultaneously running processes (0 = default based on host CPUs, < 0 means unlimited).
	MaxConcurrency int

	// Stdout is the default standard output writer for commands when PrefixedOutput is false.
	Stdout io.Writer

	// Stderr is the default standard error writer for commands when PrefixedOutput is false.
	Stderr io.Writer

	// Env specifies base environment variables inherited by all commands.
	Env []string

	// Dir specifies the default working directory for all commands.
	Dir string

	// PrefixedOutput enables concurrent line capturing with [id:1] and [id:2] stream tags,
	// along with start and completion lifecycle summaries (* * started / * * completed).
	PrefixedOutput bool

	// SuppressLifecycleLog suppresses * * started and * * completed lifecycle lines in PrefixedOutput mode.
	SuppressLifecycleLog bool

	// Output is the destination writer for prefixed lines when PrefixedOutput is true (defaults to Stderr, or os.Stderr).
	Output io.Writer

	// IDWidth sets the minimum column width for padding IDs when PrefixedOutput is true.
	IDWidth int

	// MaxLineLen sets the maximum line byte length before chunking (0 = default 64KB).
	MaxLineLen int

	// BeforeProcess is an optional hook invoked before each command executes.
	BeforeProcess func(cmd *execpool.Command) error

	// AfterProcess is an optional hook invoked after each command finishes.
	AfterProcess func(res *execpool.CommandResult) (ignoreOriginalErr bool, err error)
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// Runner orchestrates concurrent process execution with optional line-prefixed output streaming.
type Runner struct {
	pool    *execpool.Pool
	capture *capture.Capture
}

// New creates a new Runner with the specified options.
func New(ctx context.Context, opts Options) *Runner {
	var cap *capture.Capture
	var safeOut *syncWriter
	logLifecycle := opts.PrefixedOutput && !opts.SuppressLifecycleLog

	var widthMu sync.Mutex
	maxIDWidth := opts.IDWidth

	getWidth := func(id string) int {
		widthMu.Lock()
		defer widthMu.Unlock()
		if len(id) > maxIDWidth {
			maxIDWidth = len(id)
		}
		return maxIDWidth
	}

	if opts.PrefixedOutput || logLifecycle {
		out := opts.Output
		if out == nil {
			if opts.Stderr != nil {
				out = opts.Stderr
			} else {
				out = os.Stderr
			}
		}
		safeOut = &syncWriter{w: out}

		if opts.PrefixedOutput {
			cap = capture.New(capture.Options{
				Out:        safeOut,
				IDWidth:    opts.IDWidth,
				MaxLineLen: opts.MaxLineLen,
			})
		}
	}

	poolOpts := execpool.Options{
		MaxConcurrency: opts.MaxConcurrency,
		BeforeProcess: func(cmd *execpool.Command) error {
			if cmd.Dir == "" && opts.Dir != "" {
				cmd.Dir = opts.Dir
			}
			if len(opts.Env) > 0 {
				cmd.Env = append(append([]string{}, opts.Env...), cmd.Env...)
			}

			if logLifecycle && safeOut != nil {
				w := getWidth(cmd.ID)
				if cap != nil {
					cap.SetIDWidth(w)
				}
				fmt.Fprintf(safeOut, "%-*s * * started\n", w, cmd.ID)
			}

			if cap != nil {
				if err := cap.AttachCommand(cmd); err != nil {
					return fmt.Errorf("failed to attach capture: %w", err)
				}
			} else {
				if cmd.Stdout == nil && opts.Stdout != nil {
					cmd.Stdout = opts.Stdout
				}
				if cmd.Stderr == nil && opts.Stderr != nil {
					cmd.Stderr = opts.Stderr
				}
			}

			if opts.BeforeProcess != nil {
				if err := opts.BeforeProcess(cmd); err != nil {
					return err
				}
			}
			return nil
		},
		AfterProcess: func(res *execpool.CommandResult) (bool, error) {
			if cap != nil && res != nil && res.Command != nil {
				cap.Done(res.Command.ID)
			}
			if logLifecycle && safeOut != nil && res != nil && res.Command != nil {
				id := res.Command.ID
				w := getWidth(id)
				statusStr := "unknown"
				durStr := "unknown"
				if res.Status != "" {
					statusStr = string(res.Status)
				}
				if res.StartTime != nil && res.EndTime != nil {
					durStr = res.EndTime.Sub(*res.StartTime).String()
				}
				if res.Signal != "" {
					fmt.Fprintf(safeOut, "%-*s * * %s (signal: %s, duration: %s)\n", w, id, statusStr, res.Signal, durStr)
				} else {
					exitStr := "none"
					if res.ExitCode != nil {
						exitStr = fmt.Sprintf("%d", *res.ExitCode)
					}
					fmt.Fprintf(safeOut, "%-*s * * %s (exit: %s, duration: %s)\n", w, id, statusStr, exitStr, durStr)
				}
			}
			if opts.AfterProcess != nil {
				return opts.AfterProcess(res)
			}
			return false, nil
		},
	}

	return &Runner{
		pool:    execpool.New(ctx, poolOpts),
		capture: cap,
	}
}

// Prefixed creates a new Runner with PrefixedOutput enabled,
// streaming tagged lines and start/completion summaries to os.Stderr by default.
func Prefixed(ctx context.Context, opts Options) *Runner {
	opts.PrefixedOutput = true
	return New(ctx, opts)
}

// Run creates and submits a command with the given executable and arguments.
func (r *Runner) Run(cmd string, args ...string) *execpool.Job {
	return r.pool.Cmd(cmd, args...)
}

// Cmd creates and submits a command with the given executable and arguments.
func (r *Runner) Cmd(cmd string, args ...string) *execpool.Job {
	return r.pool.Cmd(cmd, args...)
}

// Push submits an execpool.Command to the runner.
func (r *Runner) Push(cmd execpool.Command) *execpool.Job {
	return r.pool.Push(cmd)
}

// Wait blocks until all jobs finish or are cancelled. If PrefixedOutput is enabled, it flushes remaining output.
func (r *Runner) Wait() error {
	err := r.pool.Wait()
	if r.capture != nil {
		_ = r.capture.Close()
	}
	return err
}

// MustWait blocks until all jobs finish and panics if any job failed.
// On success, it returns the results for all tracked jobs.
func (r *Runner) MustWait() []*execpool.CommandResult {
	errutil.Check(r.Wait())
	return r.Results()
}

// Stop initiates graceful shutdown of all running jobs.
func (r *Runner) Stop() error {
	return r.pool.Stop()
}

// Kill forcefully terminates all running jobs.
func (r *Runner) Kill() error {
	return r.pool.Kill()
}

// Signal broadcasts an OS signal to all running jobs.
func (r *Runner) Signal(sig os.Signal) error {
	return r.pool.Signal(sig)
}

// Close gracefully terminates the pool and flushes any active capture streams.
func (r *Runner) Close() error {
	poolErr := r.pool.Close()
	if r.capture != nil {
		if capErr := r.capture.Close(); capErr != nil && poolErr == nil {
			return fmt.Errorf("failed to close capture: %w", capErr)
		}
	}
	if poolErr != nil {
		return fmt.Errorf("failed to close pool: %w", poolErr)
	}
	return nil
}

// Results returns results for all tracked jobs in order of submission.
func (r *Runner) Results() []*execpool.CommandResult {
	return r.pool.Results()
}

// Pool returns the underlying low-level execpool.Pool.
func (r *Runner) Pool() *execpool.Pool {
	return r.pool
}

// MaxConcurrency returns the effective maximum number of concurrent jobs allowed (or <= 0 if unlimited).
func (r *Runner) MaxConcurrency() int {
	return r.pool.MaxConcurrency()
}

// Capture returns the underlying capture instance, if enabled.
func (r *Runner) Capture() *capture.Capture {
	return r.capture
}

// Cmd creates an execpool.Command parsed from arguments.
func Cmd(cmd string, args ...string) execpool.Command {
	return execpool.Cmd(cmd, args...)
}

// WaitAll blocks until all specified jobs complete and returns the first error encountered.
func WaitAll(jobs ...*execpool.Job) error {
	return execpool.WaitAll(jobs...)
}

// StopAll sends SIGTERM to all specified jobs and returns the first error encountered.
func StopAll(jobs ...*execpool.Job) error {
	return execpool.StopAll(jobs...)
}

// KillAll sends SIGKILL to all specified jobs and returns the first error encountered.
func KillAll(jobs ...*execpool.Job) error {
	return execpool.KillAll(jobs...)
}

// MustWaitAll blocks until all specified jobs complete and panics if any job returns an error.
// On success, it returns results for all specified jobs.
func MustWaitAll(jobs ...*execpool.Job) []*execpool.CommandResult {
	return execpool.MustWaitAll(jobs...)
}

// MustStopAll sends SIGTERM to all specified jobs and panics if any error occurs.
func MustStopAll(jobs ...*execpool.Job) {
	execpool.MustStopAll(jobs...)
}

// MustKillAll sends SIGKILL to all specified jobs and panics if any error occurs.
func MustKillAll(jobs ...*execpool.Job) {
	execpool.MustKillAll(jobs...)
}

// CatchAndExit recovers from panics in the current goroutine, exiting cleanly without runtime stack traces.
func CatchAndExit() {
	execpool.CatchAndExit()
}

// Check panics if err is not nil.
func Check(err error) {
	errutil.Check(err)
}

// Checkf panics with a formatted error message if err is not nil.
func Checkf(err error, format string, args ...any) {
	errutil.Checkf(err, format, args...)
}

// Must returns val if err is nil, or panics with err if err is not nil.
func Must[T any](val T, err error) T {
	return errutil.Must(val, err)
}

// Must2 returns (v1, v2) if err is nil, or panics with err if err is not nil.
func Must2[T1, T2 any](v1 T1, v2 T2, err error) (T1, T2) {
	return errutil.Must2(v1, v2, err)
}

