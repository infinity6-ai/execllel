package execllel

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// Options configures the Execllel execution pool.
type Options struct {
	// MaxConcurrency limits simultaneously running processes (<= 0 means unlimited).
	MaxConcurrency int `json:"max_concurrency,omitempty"`

	// BeforeProcess is an optional hook invoked before each command executes,
	// allowing modification of Dir, Env, Stdout, Stderr, etc.
	// If it returns an error, process execution is aborted and the job is marked as StatusFailed.
	BeforeProcess func(cmd *Command) error `json:"-"`

	// AfterProcess is an optional hook invoked after each command finishes executing,
	// providing the final result for cleanup, logging, or metrics.
	// Returning ignoreOriginalErr=true suppresses the original process error.
	// Returning err!=nil marks the command as failed (joined with original error if ignoreOriginalErr=false,
	// or replacing original error if ignoreOriginalErr=true).
	AfterProcess func(res *CommandResult) (ignoreOriginalErr bool, err error) `json:"-"`
}

// Execllel manages concurrent process execution with dependency handling and lifecycle controls.
type Execllel struct {
	opts   Options
	ctx    context.Context
	cancel context.CancelFunc

	mu         sync.RWMutex
	jobs       []*Job
	jobsByID   map[string]*Job
	activeJobs map[string]*Job

	sem chan struct{}
	wg  sync.WaitGroup

	stopped   bool
	killed    bool
	closed    bool
	closeOnce sync.Once
	errOnce   sync.Once
	firstErr  error
}

// New creates a new execution pool bound to ctx with the specified options.
func New(ctx context.Context, opts Options) *Execllel {
	if ctx == nil {
		ctx = context.Background()
	}
	execCtx, cancel := context.WithCancel(ctx)

	var sem chan struct{}
	if opts.MaxConcurrency > 0 {
		sem = make(chan struct{}, opts.MaxConcurrency)
	}

	return &Execllel{
		opts:       opts,
		ctx:        execCtx,
		cancel:     cancel,
		jobsByID:   make(map[string]*Job),
		activeJobs: make(map[string]*Job),
		sem:        sem,
	}
}

// Cmd creates a Command initialized with the specified binary and arguments.
func Cmd(cmd string, args ...string) Command {
	var cmdSlice []string
	if cmd != "" || len(args) > 0 {
		cmdSlice = append([]string{cmd}, args...)
	}
	return Command{
		Name: cmd,
		Cmd:  cmdSlice,
	}
}

// PushCmd creates a Command from the given binary and arguments and submits it to the pool.
func (x *Execllel) PushCmd(cmd string, args ...string) *Job {
	return x.Push(Cmd(cmd, args...))
}

// Push submits a command to the pool and returns a Job handle.
func (x *Execllel) Push(cmd Command) *Job {
	x.mu.Lock()
	defer x.mu.Unlock()

	id := cmd.ID
	if id == "" {
		id = strconv.Itoa(len(x.jobs))
		cmd.ID = id
	}

	job := newJob(id, cmd, x)
	x.jobs = append(x.jobs, job)
	x.jobsByID[id] = job

	if x.closed || x.killed {
		job.status = StatusKilled
		job.err = fmt.Errorf("pool is closed/killed: cannot execute job %s", id)
		job.result.Status = StatusKilled
		job.result.ErrMessage = job.err.Error()
		close(job.doneChan)
		return job
	}

	if x.stopped {
		job.status = StatusStopped
		job.err = fmt.Errorf("pool is stopped: cannot execute job %s", id)
		job.result.Status = StatusStopped
		job.result.ErrMessage = job.err.Error()
		close(job.doneChan)
		return job
	}

	x.wg.Add(1)
	go x.runJob(job)

	return job
}

func (x *Execllel) recordError(err error) {
	if err == nil {
		return
	}
	x.errOnce.Do(func() {
		x.firstErr = err
	})
}

func (x *Execllel) cancelPendingJob(job *Job, status JobStatus, reason error) {
	job.mu.Lock()
	defer job.mu.Unlock()
	defer x.wg.Done()

	if job.status == StatusPending {
		job.status = status
		job.err = reason
		job.result.Status = status
		job.result.ErrMessage = reason.Error()
		close(job.doneChan)
	}
}

func (x *Execllel) runJob(job *Job) {
	if x.ctx.Err() != nil {
		x.cancelPendingJob(job, StatusStopped, fmt.Errorf("execution cancelled: %w", x.ctx.Err()))
		return
	}

	if x.sem != nil {
		select {
		case x.sem <- struct{}{}:
			defer func() { <-x.sem }()
		case <-x.ctx.Done():
			x.cancelPendingJob(job, StatusStopped, fmt.Errorf("execution cancelled while waiting for concurrency slot: %w", x.ctx.Err()))
			return
		}
	}

	x.executeJob(job)
}

func (x *Execllel) executeJob(job *Job) {
	job.mu.Lock()
	if job.status != StatusPending {
		job.mu.Unlock()
		x.wg.Done()
		return
	}

	if x.opts.BeforeProcess != nil {
		if err := x.opts.BeforeProcess(&job.cmd); err != nil {
			hookErr := fmt.Errorf("before process hook failed for command %s: %w", job.id, err)
			job.status = StatusFailed
			job.err = hookErr
			job.result.Status = StatusFailed
			job.result.ErrMessage = hookErr.Error()
			job.mu.Unlock()

			var ignoreBeforeErr bool
			var afterErr error
			if x.opts.AfterProcess != nil {
				ignoreBeforeErr, afterErr = x.opts.AfterProcess(job.result)
				if afterErr != nil {
					hookErr := fmt.Errorf("after process hook failed for command %s: %w", job.id, afterErr)
					job.mu.Lock()
					if !ignoreBeforeErr {
						job.err = fmt.Errorf("%w; %w", job.err, hookErr)
					} else {
						job.err = hookErr
					}
					job.result.ErrMessage = job.err.Error()
					job.mu.Unlock()
					x.recordError(job.err)
				}
			}

			if afterErr == nil && !ignoreBeforeErr {
				x.recordError(job.err)
			}

			close(job.doneChan)
			x.wg.Done()
			return
		}
	}

	if len(job.cmd.Cmd) == 0 {
		job.status = StatusFailed
		job.err = fmt.Errorf("command is empty")
		job.result.Status = StatusFailed
		job.result.ErrMessage = job.err.Error()
		job.mu.Unlock()

		var ignoreEmptyErr bool
		var afterErr error
		if x.opts.AfterProcess != nil {
			ignoreEmptyErr, afterErr = x.opts.AfterProcess(job.result)
			if afterErr != nil {
				hookErr := fmt.Errorf("after process hook failed for command %s: %w", job.id, afterErr)
				job.mu.Lock()
				if !ignoreEmptyErr {
					job.err = fmt.Errorf("%w; %w", job.err, hookErr)
				} else {
					job.err = hookErr
				}
				job.result.ErrMessage = job.err.Error()
				job.mu.Unlock()
				x.recordError(job.err)
			}
		}

		if afterErr == nil && !ignoreEmptyErr {
			x.recordError(job.err)
		}

		close(job.doneChan)
		x.wg.Done()
		return
	}

	cmdCtx := x.ctx
	if job.cmd.Timeout > 0 {
		var cancel context.CancelFunc
		cmdCtx, cancel = context.WithTimeout(x.ctx, job.cmd.Timeout)
		job.cancelCmd = cancel
		defer cancel()
	}

	osCmd := exec.CommandContext(cmdCtx, job.cmd.Cmd[0], job.cmd.Cmd[1:]...)
	osCmd.Stdin = nil // explicitly disconnected to prevent race conditions & SIGTTIN

	if job.cmd.Dir != "" {
		osCmd.Dir = job.cmd.Dir
	}

	env := os.Environ()
	if len(job.cmd.Env) > 0 {
		env = append(env, job.cmd.Env...)
	}
	osCmd.Env = env

	setupSysProcAttr(osCmd)
	osCmd.Cancel = func() error {
		return cancelProcessGroup(osCmd)
	}
	osCmd.WaitDelay = 2 * time.Second
	osCmd.Stdout = job.cmd.Stdout
	osCmd.Stderr = job.cmd.Stderr

	job.osCmd = osCmd
	job.status = StatusRunning
	startTime := time.Now()
	job.result.Status = StatusRunning
	job.result.StartTime = &startTime
	job.mu.Unlock()

	x.mu.Lock()
	x.activeJobs[job.id] = job
	x.mu.Unlock()

	defer func() {
		x.mu.Lock()
		delete(x.activeJobs, job.id)
		x.mu.Unlock()
		x.wg.Done()
	}()

	err := osCmd.Start()
	if err != nil {
		endTime := time.Now()
		exitCode := -1
		job.mu.Lock()
		job.status = StatusFailed
		job.err = fmt.Errorf("failed to start command %s: %w", job.id, err)
		job.result.Status = StatusFailed
		job.result.ExitCode = &exitCode
		job.result.EndTime = &endTime
		job.result.ErrMessage = job.err.Error()
		job.mu.Unlock()

		var ignoreStartErr bool
		var afterErr error
		if x.opts.AfterProcess != nil {
			ignoreStartErr, afterErr = x.opts.AfterProcess(job.result)
			if afterErr != nil {
				hookErr := fmt.Errorf("after process hook failed for command %s: %w", job.id, afterErr)
				job.mu.Lock()
				if !ignoreStartErr {
					job.err = fmt.Errorf("%w; %w", job.err, hookErr)
				} else {
					job.err = hookErr
				}
				job.result.ErrMessage = job.err.Error()
				job.mu.Unlock()
				x.recordError(job.err)
			}
		}

		if afterErr == nil && !ignoreStartErr {
			x.recordError(job.err)
		}

		close(job.doneChan)
		return
	}

	if pgid := getPGID(osCmd.Process.Pid); pgid > 0 {
		job.mu.Lock()
		job.pgid = pgid
		job.mu.Unlock()
	}

	waitErr := osCmd.Wait()
	endTime := time.Now()

	exitCode := 0
	var finalErr error
	status := StatusCompleted

	if waitErr != nil {
		if exitErr, ok := waitErr.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
			status = StatusFailed
			finalErr = fmt.Errorf("command %s exited with code %d: %w", job.id, exitCode, waitErr)
		} else {
			status = StatusFailed
			finalErr = fmt.Errorf("command %s execution error: %w", job.id, waitErr)
		}
	}

	sig := extractSignal(waitErr)

	job.mu.Lock()
	if sig != "" {
		job.result.Signal = sig
	}
	if job.status == StatusStopped {
		status = StatusStopped
		finalErr = fmt.Errorf("command %s stopped: %w", job.id, waitErr)
		if job.result.Signal == "" {
			job.result.Signal = "terminated"
		}
	} else if job.status == StatusKilled {
		status = StatusKilled
		finalErr = fmt.Errorf("command %s killed: %w", job.id, waitErr)
		if job.result.Signal == "" {
			job.result.Signal = "killed"
		}
	}

	job.status = status
	job.err = finalErr
	job.result.Status = status
	job.result.ExitCode = &exitCode
	job.result.EndTime = &endTime
	if finalErr != nil {
		job.result.ErrMessage = finalErr.Error()
	}
	job.mu.Unlock()

	var ignoreProcessErr bool
	var afterErr error
	if x.opts.AfterProcess != nil {
		ignoreProcessErr, afterErr = x.opts.AfterProcess(job.result)
		if afterErr != nil {
			hookErr := fmt.Errorf("after process hook failed for command %s: %w", job.id, afterErr)
			job.mu.Lock()
			job.status = StatusFailed
			if job.err != nil && !ignoreProcessErr {
				job.err = fmt.Errorf("%w; %w", job.err, hookErr)
			} else {
				job.err = hookErr
			}
			job.result.Status = StatusFailed
			job.result.ErrMessage = job.err.Error()
			job.mu.Unlock()

			x.recordError(job.err)
		}
	}

	if job.err != nil && !ignoreProcessErr && afterErr == nil {
		x.recordError(job.err)
	}

	close(job.doneChan)
}

// Stop initiates graceful shutdown: stops dispatching pending jobs and sends SIGTERM to active jobs.
func (x *Execllel) Stop() error {
	x.mu.Lock()
	if x.stopped || x.killed || x.closed {
		x.mu.Unlock()
		return nil
	}
	x.stopped = true
	active := make([]*Job, 0, len(x.activeJobs))
	for _, j := range x.activeJobs {
		active = append(active, j)
	}
	x.mu.Unlock()

	x.cancel()

	var firstErr error
	for _, j := range active {
		if err := j.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	if firstErr != nil {
		return fmt.Errorf("error during Stop: %w", firstErr)
	}
	return nil
}

// Kill initiates immediate shutdown: cancels pending jobs and sends SIGKILL to active jobs.
func (x *Execllel) Kill() error {
	x.mu.Lock()
	if x.killed || x.closed {
		x.mu.Unlock()
		return nil
	}
	x.killed = true
	active := make([]*Job, 0, len(x.activeJobs))
	for _, j := range x.activeJobs {
		active = append(active, j)
	}
	x.mu.Unlock()

	x.cancel()

	var firstErr error
	for _, j := range active {
		if err := j.Kill(); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	if firstErr != nil {
		return fmt.Errorf("error during Kill: %w", firstErr)
	}
	return nil
}

// Signal broadcasts an arbitrary OS signal to all currently running process groups without stopping the pool.
func (x *Execllel) Signal(sig os.Signal) error {
	x.mu.RLock()
	active := make([]*Job, 0, len(x.activeJobs))
	for _, j := range x.activeJobs {
		active = append(active, j)
	}
	x.mu.RUnlock()

	var firstErr error
	for _, j := range active {
		if err := j.Signal(sig); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Wait blocks until all jobs have completed or finished terminating.
func (x *Execllel) Wait() error {
	x.wg.Wait()
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.firstErr
}

// MustWait blocks until all jobs have completed or finished terminating.
// If any job encounters an unignored error, MustWait panics with that error.
// On success, it returns results for all tracked jobs in order of submission.
func (x *Execllel) MustWait() []*CommandResult {
	if err := x.Wait(); err != nil {
		panic(err)
	}
	return x.Results()
}

// Close ensures defensive teardown: executes Kill() followed by Wait(). Implements io.Closer.
func (x *Execllel) Close() error {
	x.closeOnce.Do(func() {
		_ = x.Kill()
		_ = x.Wait()
		x.mu.Lock()
		x.closed = true
		x.mu.Unlock()
	})
	return nil
}

// Results returns results for all tracked jobs in order of submission.
func (x *Execllel) Results() []*CommandResult {
	x.mu.RLock()
	defer x.mu.RUnlock()

	res := make([]*CommandResult, 0, len(x.jobs))
	for _, j := range x.jobs {
		r, _ := j.Result()
		res = append(res, r)
	}
	return res
}
