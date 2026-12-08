package execpool

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/infinity6-ai/execllel/must"
)

// JobStatus describes the current lifecycle state of a job.
type JobStatus string

const (
	StatusPending   JobStatus = "pending"
	StatusRunning   JobStatus = "running"
	StatusCompleted JobStatus = "completed"
	StatusFailed    JobStatus = "failed"
	StatusStopped   JobStatus = "stopped"
	StatusKilled    JobStatus = "killed"
	StatusSkipped   JobStatus = "skipped"
)

func (s JobStatus) String() string {
	return string(s)
}

// Command defines a single command to be executed.
type Command struct {
	ID          string        `json:"id,omitempty"`
	Name        string        `json:"name,omitempty"`
	Cmd         []string      `json:"cmd"`
	Dir         string        `json:"dir,omitempty"`
	Env         []string      `json:"env,omitempty"`
	Stdout      io.Writer     `json:"-"`
	Stderr      io.Writer     `json:"-"`
	Timeout     time.Duration `json:"timeout,omitempty"`
	IgnoreError bool          `json:"ignore_error,omitempty"`
	MustFail    bool          `json:"must_fail,omitempty"`
}

// WithMustFail inverts success criteria: the command is expected to fail with a non-zero exit code.
// If the command exits with 0, it is treated as a failure.
// If called without arguments, it defaults to true.
func (c Command) WithMustFail(mustFail ...bool) Command {
	if len(mustFail) == 0 {
		c.MustFail = true
	} else {
		c.MustFail = mustFail[0]
	}
	return c
}

// WithIgnoreError sets whether execution errors from this command should be ignored.
// If called without arguments, it defaults to true.
func (c Command) WithIgnoreError(ignore ...bool) Command {
	if len(ignore) == 0 {
		c.IgnoreError = true
	} else {
		c.IgnoreError = ignore[0]
	}
	return c
}

// WithDir sets the working directory for the command.
func (c Command) WithDir(dir string) Command {
	c.Dir = dir
	return c
}

// WithEnv appends environment variables (KEY=VAL) to the command.
func (c Command) WithEnv(env ...string) Command {
	c.Env = append(c.Env, env...)
	return c
}

// WithID sets the command identifier.
func (c Command) WithID(id string) Command {
	c.ID = id
	return c
}

// WithId sets the command identifier (alias for WithID).
func (c Command) WithId(id string) Command {
	return c.WithID(id)
}

// WithName sets the command name.
func (c Command) WithName(name string) Command {
	c.Name = name
	return c
}

// WithTimeout sets a maximum execution timeout for the command.
func (c Command) WithTimeout(timeout time.Duration) Command {
	c.Timeout = timeout
	return c
}

// WithStdout sets a custom standard output writer for the command.
func (c Command) WithStdout(w io.Writer) Command {
	c.Stdout = w
	return c
}

// WithStderr sets a custom standard error writer for the command.
func (c Command) WithStderr(w io.Writer) Command {
	c.Stderr = w
	return c
}

// WithOutput sets a custom writer for both standard output and standard error.
func (c Command) WithOutput(w io.Writer) Command {
	c.Stdout = w
	c.Stderr = w
	return c
}

// WithArgs appends additional arguments to the command.
func (c Command) WithArgs(args ...string) Command {
	c.Cmd = append(c.Cmd, args...)
	return c
}

// CommandResult stores the execution outcome of a job.
type CommandResult struct {
	Command    *Command   `json:"command"`
	Status     JobStatus  `json:"status"`
	ExitCode   *int       `json:"exit_code,omitempty"`
	Signal     string     `json:"signal,omitempty"`
	ErrMessage string     `json:"err_message,omitempty"`
	StartTime  *time.Time `json:"start_time,omitempty"`
	EndTime    *time.Time `json:"end_time,omitempty"`
}

// Job represents a single command execution handle (Future/Promise).
type Job struct {
	id          string
	cmd         Command
	pool        *Pool
	status      JobStatus
	ignoreError bool
	mustFail    bool
	mu          sync.RWMutex

	doneChan chan struct{}
	result   *CommandResult
	err      error

	osCmd     *exec.Cmd
	pgid      int
	cancelCmd context.CancelFunc
}

func newJob(id string, cmd Command, pool *Pool) *Job {
	j := &Job{
		id:          id,
		cmd:         cmd,
		pool:        pool,
		status:      StatusPending,
		ignoreError: cmd.IgnoreError,
		mustFail:    cmd.MustFail,
		doneChan:    make(chan struct{}),
	}
	j.result = &CommandResult{
		Command: &j.cmd,
		Status:  StatusPending,
	}
	return j
}

// WithMustFail inverts success criteria: the command is expected to fail with a non-zero exit code.
// If the command exits with 0, Wait() returns an error and MustWait() panics.
// If the command exits with non-zero, it is treated as a success (Wait() returns nil).
// If called without arguments, it defaults to true.
func (j *Job) WithMustFail(mustFail ...bool) *Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(mustFail) == 0 {
		j.mustFail = true
	} else {
		j.mustFail = mustFail[0]
	}
	return j
}

// IsMustFail returns whether this job is expected to fail with a non-zero exit code.
func (j *Job) IsMustFail() bool {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.mustFail
}

// WithIgnoreError sets whether execution errors from this job should be ignored.
// If called without arguments, it defaults to true.
// When ignored, Wait() returns nil, MustWait() does not panic, and pool.Wait() ignores the failure.
func (j *Job) WithIgnoreError(ignore ...bool) *Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(ignore) == 0 {
		j.ignoreError = true
	} else {
		j.ignoreError = ignore[0]
	}
	return j
}

// IsIgnoreError returns whether error suppression is enabled for this job.
func (j *Job) IsIgnoreError() bool {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.ignoreError
}

// ID returns the job's identifier.
func (j *Job) ID() string {
	return j.id
}

// Status returns the current lifecycle status of the job.
func (j *Job) Status() JobStatus {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.status
}

// Result returns a thread-safe snapshot of the execution outcome and any error encountered.
// It is valid and safe to call at any lifecycle stage (never returns a nil *CommandResult).
func (j *Job) Result() (*CommandResult, error) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	res := *j.result
	return &res, j.err
}

// Wait blocks until the job finishes or is terminated, returning any error.
// If WithIgnoreError was set, Wait returns nil even on failure.
func (j *Job) Wait() error {
	<-j.doneChan
	j.mu.RLock()
	defer j.mu.RUnlock()
	if j.ignoreError {
		return nil
	}
	return j.err
}

// Err blocks until the job finishes and returns the underlying error regardless of WithIgnoreError.
func (j *Job) Err() error {
	<-j.doneChan
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.err
}

// MustWait blocks until the job finishes or is terminated.
// If the job encounters an error, MustWait panics with that error.
// On success, it returns the *CommandResult.
func (j *Job) MustWait() *CommandResult {
	must.Must(j.Wait())
	res, _ := j.Result()
	return res
}

// WaitResult blocks until the job finishes, marks it as non-fatal (so pool.Wait() and runner.Wait()
// will not fail), and returns both (*CommandResult, error).
// This enables clean branching logic where failures are inspected and handled in user code.
func (j *Job) WaitResult() (*CommandResult, error) {
	j.WithIgnoreError()
	<-j.doneChan
	j.mu.RLock()
	defer j.mu.RUnlock()
	res := *j.result
	return &res, j.err
}

// Stop gracefully terminates the job (sending SIGTERM to its process group).
func (j *Job) Stop() error {
	j.mu.Lock()
	defer j.mu.Unlock()

	switch j.status {
	case StatusPending:
		j.status = StatusStopped
		j.err = fmt.Errorf("job %s stopped before starting", j.id)
		j.result.Status = StatusStopped
		j.result.ErrMessage = j.err.Error()
		close(j.doneChan)
		return nil

	case StatusRunning:
		j.status = StatusStopped
		var pid int
		if j.osCmd != nil && j.osCmd.Process != nil {
			pid = j.osCmd.Process.Pid
		}
		if err := terminateProcess(pid, j.pgid, j.osCmd); err != nil {
			return fmt.Errorf("failed to stop job %s: %w", j.id, err)
		}
		return nil

	default:
		return nil
	}
}

// Kill forcefully terminates the job (sending SIGKILL to its process group).
func (j *Job) Kill() error {
	j.mu.Lock()
	defer j.mu.Unlock()

	switch j.status {
	case StatusPending:
		j.status = StatusKilled
		j.err = fmt.Errorf("job %s killed before starting", j.id)
		j.result.Status = StatusKilled
		j.result.ErrMessage = j.err.Error()
		close(j.doneChan)
		return nil

	case StatusRunning:
		j.status = StatusKilled
		var pid int
		if j.osCmd != nil && j.osCmd.Process != nil {
			pid = j.osCmd.Process.Pid
		}
		if err := killProcess(pid, j.pgid, j.osCmd); err != nil {
			return fmt.Errorf("failed to kill job %s: %w", j.id, err)
		}
		return nil

	default:
		return nil
	}
}

// Signal sends an OS signal to the job's process group.
func (j *Job) Signal(sig os.Signal) error {
	j.mu.RLock()
	defer j.mu.RUnlock()

	if j.status != StatusRunning {
		return fmt.Errorf("job %s is not running (status: %s)", j.id, j.status)
	}

	var pid int
	if j.osCmd != nil && j.osCmd.Process != nil {
		pid = j.osCmd.Process.Pid
	}

	if err := signalProcess(pid, j.pgid, j.osCmd, sig); err != nil {
		return fmt.Errorf("failed to send signal %s to job %s: %w", sig, j.id, err)
	}
	return nil
}

// WaitAll blocks until all specified jobs complete and returns the first error encountered.
func WaitAll(jobs ...*Job) error {
	var firstErr error
	for _, j := range jobs {
		if err := j.Wait(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// StopAll sends SIGTERM to all specified jobs and returns the first error encountered.
func StopAll(jobs ...*Job) error {
	var firstErr error
	for _, j := range jobs {
		if err := j.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// KillAll sends SIGKILL to all specified jobs and returns the first error encountered.
func KillAll(jobs ...*Job) error {
	var firstErr error
	for _, j := range jobs {
		if err := j.Kill(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// MustWaitAll blocks until all specified jobs complete and panics if any job returns an error.
// On success, it returns results for all specified jobs.
func MustWaitAll(jobs ...*Job) []*CommandResult {
	must.Must(WaitAll(jobs...))
	res := make([]*CommandResult, len(jobs))
	for i, j := range jobs {
		r, _ := j.Result()
		res[i] = r
	}
	return res
}

// MustStopAll sends SIGTERM to all specified jobs and panics if any error occurs.
func MustStopAll(jobs ...*Job) {
	must.Must(StopAll(jobs...))
}

// MustKillAll sends SIGKILL to all specified jobs and panics if any error occurs.
func MustKillAll(jobs ...*Job) {
	must.Must(KillAll(jobs...))
}


