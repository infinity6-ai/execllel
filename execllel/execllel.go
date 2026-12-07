package execllel

import (
	"context"

	"github.com/infinity6-ai/execllel/capture"
	"github.com/infinity6-ai/execllel/execpool"
)

// Re-exported types from execpool.
type (
	// Pool manages concurrent process execution.
	Pool = execpool.Pool

	// Execllel is a backwards-compatible alias for Pool.
	Execllel = execpool.Pool

	// Options configures the execution pool.
	Options = execpool.Options

	// Command defines a single command to be executed.
	Command = execpool.Command

	// CommandResult stores the execution outcome of a job.
	CommandResult = execpool.CommandResult

	// Job represents a single command execution handle.
	Job = execpool.Job

	// JobStatus describes the current lifecycle state of a job.
	JobStatus = execpool.JobStatus
)

// Re-exported status constants from execpool.
const (
	StatusPending   = execpool.StatusPending
	StatusRunning   = execpool.StatusRunning
	StatusCompleted = execpool.StatusCompleted
	StatusFailed    = execpool.StatusFailed
	StatusStopped   = execpool.StatusStopped
	StatusKilled    = execpool.StatusKilled
)

// Re-exported capture types.
type (
	// Capture manages concurrent line prefixing for multiple command streams.
	Capture = capture.Capture

	// CaptureOptions configures line capturing and prefixed streaming.
	CaptureOptions = capture.Options
)

// New creates a new execution pool bound to ctx with the specified options.
func New(ctx context.Context, opts Options) *Pool {
	return execpool.New(ctx, opts)
}

// Cmd creates a Command initialized with the specified binary and arguments.
func Cmd(cmd string, args ...string) Command {
	return execpool.Cmd(cmd, args...)
}

// WaitAll blocks until all specified jobs complete and returns the first error encountered.
func WaitAll(jobs ...*Job) error {
	return execpool.WaitAll(jobs...)
}

// StopAll sends SIGTERM to all specified jobs and returns the first error encountered.
func StopAll(jobs ...*Job) error {
	return execpool.StopAll(jobs...)
}

// KillAll sends SIGKILL to all specified jobs and returns the first error encountered.
func KillAll(jobs ...*Job) error {
	return execpool.KillAll(jobs...)
}

// CatchAndExit recovers from any panic occurring within the current goroutine (typically in main).
// If a panic was triggered:
//   - If the panic value is an error (such as from MustWait), it prints the error to stderr.
//     If the error wraps an *exec.ExitError, it exits with the child process exit code; otherwise code 1.
//   - If the panic value is not an error, it prints the value to stderr and exits with code 1.
//
// If no panic occurred, CatchAndExit is a no-op.
func CatchAndExit() {
	execpool.CatchAndExit()
}

// NewCapture creates a new Capture instance with the provided options.
func NewCapture(opts CaptureOptions) *Capture {
	return capture.New(opts)
}
