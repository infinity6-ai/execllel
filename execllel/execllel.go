package execllel

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/infinity6-ai/execllel/capture"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procpool"
)

// Options configures the high-level Runner.
type Options struct {
	// ProcPool manages process slot concurrency across runners and pipelines (defaults to procpool.Default()).
	ProcPool *procpool.Pool

	// SkipFilter filters and cleanly skips command execution by ID or regular expression.
	SkipFilter *execpool.SkipFilter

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

	// ShowCommands prints the full command line when tasks start (defaults to os.Getenv(capture.EnvShowCommands)).
	ShowCommands bool

	// MaxLineLen sets the maximum line byte length before chunking (0 = default 64KB).
	MaxLineLen int

	// Color explicitly enables or disables ANSI coloring for IDs (nil = auto-detect via TTY and NO_COLOR).
	Color *bool

	// BeforeProcess is an optional hook invoked before each command executes.
	BeforeProcess func(cmd *execpool.Command) error

	// AfterProcess is an optional hook invoked after each command finishes.
	AfterProcess func(res *execpool.CommandResult) (ignoreOriginalErr bool, err error)
}

// Runner orchestrates concurrent process execution with optional line-prefixed output streaming.
type Runner struct {
	pool    *execpool.Pool
	capture *capture.Capture
}

// New creates a new Runner with the specified options.
func New(ctx context.Context, opts Options) *Runner {
	var cap *capture.Capture
	logLifecycle := opts.PrefixedOutput && !opts.SuppressLifecycleLog

	if opts.PrefixedOutput {
		out := opts.Output
		if out == nil {
			if opts.Stderr != nil {
				out = opts.Stderr
			} else {
				out = os.Stderr
			}
		}

		cap = capture.New(capture.Options{
			Out:          out,
			IDWidth:      opts.IDWidth,
			MaxLineLen:   opts.MaxLineLen,
			Color:        opts.Color,
			ShowCommands: opts.ShowCommands,
		})
	}

	pp := opts.ProcPool
	if pp == nil {
		pp = procpool.Default()
	}
	opts.ProcPool = pp

	poolOpts := execpool.Options{
		ProcPool: pp,
		BeforeProcess: func(cmd *execpool.Command) error {
			if opts.SkipFilter != nil && opts.SkipFilter.Matches(cmd.ID) {
				if logLifecycle && cap != nil {
					cap.Skipped(cmd.ID)
				}
				return execpool.ErrSkip
			}

			if cmd.Dir == "" && opts.Dir != "" {
				cmd.Dir = opts.Dir
			}
			if len(opts.Env) > 0 {
				cmd.Env = append(append([]string{}, opts.Env...), cmd.Env...)
			}

			if logLifecycle && cap != nil {
				cap.StartedCommand(cmd)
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
				if res.Status != execpool.StatusSkipped && logLifecycle {
					cap.Completed(res)
				} else {
					cap.Done(res.Command.ID)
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

// Exec runs a command and blocks until it finishes, returning (*CommandResult, error).
// The command is automatically marked as non-fatal so runner.Wait() will not fail,
// enabling clean branching logic based on the returned error or exit code.
func (r *Runner) Exec(cmd string, args ...string) (*execpool.CommandResult, error) {
	return r.Cmd(cmd, args...).WaitResult()
}

// Command creates an unsubmitted execpool.Command with smart ID and env var parsing,
// which can be customized with WithDir, WithEnv, WithTimeout, etc. before submitting via Push.
func (r *Runner) Command(cmd string, args ...string) execpool.Command {
	return execpool.Cmd(cmd, args...)
}

// Push submits an execpool.Command to the runner.
func (r *Runner) Push(cmd execpool.Command) *execpool.Job {
	return r.pool.Push(cmd)
}

// Wait blocks until all jobs finish or are cancelled.
func (r *Runner) Wait() error {
	return r.pool.Wait()
}

// MustWait blocks until all jobs finish and panics if any job failed.
// On success, it returns the results for all tracked jobs.
func (r *Runner) MustWait() []*execpool.CommandResult {
	must.Must(r.Wait())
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

// ProcPool returns the underlying procpool.Pool used by this runner.
func (r *Runner) ProcPool() *procpool.Pool {
	return r.pool.ProcPool()
}

// Capture returns the underlying capture instance, if enabled.
func (r *Runner) Capture() *capture.Capture {
	return r.capture
}

// Cmd creates an execpool.Command parsed from arguments.
func Cmd(cmd string, args ...string) execpool.Command {
	return execpool.Cmd(cmd, args...)
}

// RunOne runs a single command in an isolated runner, waits for completion, and returns the result and any error.
func RunOne(ctx context.Context, cmd execpool.Command) (*execpool.CommandResult, error) {
	r := New(ctx, Options{ProcPool: procpool.New(1)})
	defer func() { _ = r.Close() }()

	job := r.Push(cmd)
	err := job.Wait()
	res, _ := job.Result()
	return res, err
}

// RunOneCmd runs a command parsed from cmd and args in an isolated runner, waits for completion, and returns the result and any error.
func RunOneCmd(ctx context.Context, cmd string, args ...string) (*execpool.CommandResult, error) {
	return RunOne(ctx, Cmd(cmd, args...))
}

// MustRunOne runs cmd via RunOne and panics if an execution error occurs.
func MustRunOne(ctx context.Context, cmd execpool.Command) *execpool.CommandResult {
	res, err := RunOne(ctx, cmd)
	must.Must(err)
	return res
}

// MustRunOneCmd runs cmd and args via RunOneCmd and panics if an execution error occurs.
func MustRunOneCmd(ctx context.Context, cmd string, args ...string) *execpool.CommandResult {
	res, err := RunOneCmd(ctx, cmd, args...)
	must.Must(err)
	return res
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

// Must panics if err is not nil.
func Must(err error) {
	must.Must(err)
}

// Mustf panics with a formatted error message if err is not nil.
func Mustf(err error, format string, args ...any) {
	must.Mustf(err, format, args...)
}

// Must1 returns val if err is nil, or panics with err if err is not nil.
func Must1[T any](val T, err error) T {
	return must.Must1(val, err)
}

// Must2 returns (v1, v2) if err is nil, or panics with err if err is not nil.
func Must2[T1, T2 any](v1 T1, v2 T2, err error) (T1, T2) {
	return must.Must2(v1, v2, err)
}

// MustVal returns val if err is nil, or panics with err if err is not nil.
func MustVal[T any](val T, err error) T {
	return must.Must1(val, err)
}

