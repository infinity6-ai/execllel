package execpool

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procpool"
)

// ErrSkip can be returned by BeforeProcess to cleanly skip command execution without treating it as an error.
var ErrSkip = errors.New("skip command")

// EnvProc is the environment variable used by execllel to trigger virtual proc execution.
const EnvProc = "EXECLLEL_PROC"

// ProcResolver determines if a command name corresponds to a registered virtual proc.
type ProcResolver interface {
	HasProc(name string) bool
}

var (
	procResolverMu sync.RWMutex
	procResolver   ProcResolver
)

// RegisterProcResolver registers a global resolver for virtual procs.
func RegisterProcResolver(r ProcResolver) {
	procResolverMu.Lock()
	defer procResolverMu.Unlock()
	procResolver = r
}

func getProcResolver() ProcResolver {
	procResolverMu.RLock()
	defer procResolverMu.RUnlock()
	return procResolver
}

// Options configures the execution pool.
type Options struct {
	// ProcPool manages process slot concurrency (defaults to procpool.Default()).
	ProcPool *procpool.Pool `json:"-"`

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

// Pool manages concurrent process execution with dependency handling and lifecycle controls.
type Pool struct {
	opts   Options
	ctx    context.Context
	cancel context.CancelFunc

	mu         sync.RWMutex
	jobs       []*Job
	jobsByID   map[string]*Job
	activeJobs map[string]*Job

	procPool *procpool.Pool
	wg       sync.WaitGroup

	stopped     bool
	killed      bool
	closed      bool
	closeOnce   sync.Once
	errOnce     sync.Once
	firstErrJob *Job
	firstErr    error
}

// Execllel is a type alias for Pool to support backwards compatibility.
type Execllel = Pool

// New creates a new execution pool bound to ctx with the specified options.
func New(ctx context.Context, opts Options) *Pool {
	if p := os.Getenv(EnvProc); p != "" {
		fmt.Fprintf(os.Stderr, "execllel: fatal: child process spawned for virtual proc %q but procs.Init() was not called at entry point (e.g. main/TestMain)\n", p)
		os.Exit(126)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	execCtx, cancel := context.WithCancel(ctx)

	pp := opts.ProcPool
	if pp == nil {
		pp = procpool.Default()
	}
	opts.ProcPool = pp

	return &Pool{
		opts:       opts,
		ctx:        execCtx,
		cancel:     cancel,
		jobsByID:   make(map[string]*Job),
		activeJobs: make(map[string]*Job),
		procPool:   pp,
	}
}

func isEnvVar(s string) bool {
	idx := strings.IndexByte(s, '=')
	if idx <= 0 {
		return false
	}
	key := s[:idx]
	for i, r := range key {
		if i == 0 {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && r != '_' {
				return false
			}
		} else {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
				return false
			}
		}
	}
	return true
}

// Cmd creates a Command parsed from arguments.
//
// Syntax:
//   [id:<job-id>] [KEY=VALUE ...] [command] [args ...]
//
// Examples:
//   Cmd("echo", "hello")
//   Cmd("id:clean", "rm", "-rf", "target/")
//   Cmd("GOOS=linux", "GOARCH=amd64", "go", "build", ".")
//   Cmd("id:build", "GOOS=linux", "go", "build", "-tags=prod")
func Cmd(cmd string, args ...string) Command {
	var id string
	var env []string

	allArgs := make([]string, 0, 1+len(args))
	if cmd != "" || len(args) > 0 {
		allArgs = append(allArgs, cmd)
		allArgs = append(allArgs, args...)
	}

	i := 0
	n := len(allArgs)

	if i < n && strings.HasPrefix(allArgs[i], "id:") {
		id = strings.TrimPrefix(allArgs[i], "id:")
		i++
	}

	for i < n && isEnvVar(allArgs[i]) {
		env = append(env, allArgs[i])
		i++
	}

	var cmdSlice []string
	var name string
	if i < n {
		if allArgs[i] != "" || i+1 < n {
			cmdSlice = append([]string{}, allArgs[i:]...)
			name = cmdSlice[0]
		}
	}

	return Command{
		ID:   id,
		Name: name,
		Cmd:  cmdSlice,
		Env:  env,
	}
}

// Cmd creates a Command from the given arguments and submits it to the pool.
func (p *Pool) Cmd(cmd string, args ...string) *Job {
	return p.Push(Cmd(cmd, args...))
}

// Command creates an unsubmitted Command from the given arguments, ready to be customized with WithDir, WithEnv, etc.
func (p *Pool) Command(cmd string, args ...string) Command {
	return Cmd(cmd, args...)
}

// Push submits a command to the pool and returns a Job handle.
func (p *Pool) Push(cmd Command) *Job {
	p.mu.Lock()
	defer p.mu.Unlock()

	id := cmd.ID
	if id == "" {
		id = strconv.Itoa(len(p.jobs))
		cmd.ID = id
	}

	job := newJob(id, cmd, p)
	p.jobs = append(p.jobs, job)
	p.jobsByID[id] = job

	if p.closed || p.killed {
		job.status = StatusKilled
		job.err = fmt.Errorf("pool is closed/killed: cannot execute job %s", id)
		job.result.Status = StatusKilled
		job.result.ErrMessage = job.err.Error()
		close(job.doneChan)
		return job
	}

	if p.stopped {
		job.status = StatusStopped
		job.err = fmt.Errorf("pool is stopped: cannot execute job %s", id)
		job.result.Status = StatusStopped
		job.result.ErrMessage = job.err.Error()
		close(job.doneChan)
		return job
	}

	p.wg.Add(1)
	go p.runJob(job)

	return job
}

// MaxConcurrency returns the effective maximum number of concurrent jobs allowed (or <= 0 if unlimited).
func (p *Pool) MaxConcurrency() int {
	if p.procPool != nil {
		return p.procPool.Size()
	}
	return 0
}

// ProcPool returns the underlying procpool.Pool used by this pool.
func (p *Pool) ProcPool() *procpool.Pool {
	return p.procPool
}

func (p *Pool) recordError(err error) {
	if err == nil {
		return
	}
	p.errOnce.Do(func() {
		p.firstErr = err
	})
}

func (p *Pool) recordJobError(job *Job, err error) {
	if err == nil || (job != nil && job.IsIgnoreError()) {
		return
	}
	p.errOnce.Do(func() {
		p.firstErrJob = job
		p.firstErr = err
	})
}

func (p *Pool) cancelPendingJob(job *Job, status JobStatus, reason error) {
	job.mu.Lock()
	defer job.mu.Unlock()
	defer p.wg.Done()

	if job.status == StatusPending {
		job.status = status
		job.err = reason
		job.result.Status = status
		job.result.ErrMessage = reason.Error()
		close(job.doneChan)
	}
}

func (p *Pool) runJob(job *Job) {
	if p.ctx.Err() != nil {
		p.cancelPendingJob(job, StatusStopped, fmt.Errorf("execution cancelled: %w", p.ctx.Err()))
		return
	}

	release, err := p.procPool.Acquire(p.ctx)
	if err != nil {
		p.cancelPendingJob(job, StatusStopped, fmt.Errorf("execution cancelled while waiting for concurrency slot: %w", err))
		return
	}
	defer release()

	p.executeJob(job)
}

func (p *Pool) executeJob(job *Job) {
	job.mu.Lock()
	if job.status != StatusPending {
		job.mu.Unlock()
		p.wg.Done()
		return
	}

	if p.opts.BeforeProcess != nil {
		if err := p.opts.BeforeProcess(&job.cmd); err != nil {
			if errors.Is(err, ErrSkip) {
				job.status = StatusSkipped
				job.result.Status = StatusSkipped
				job.err = nil
				job.mu.Unlock()

				if p.opts.AfterProcess != nil {
					_, afterErr := p.opts.AfterProcess(job.result)
					if afterErr != nil {
						p.recordError(afterErr)
					}
				}

				close(job.doneChan)
				p.wg.Done()
				return
			}

			hookErr := fmt.Errorf("before process hook failed for command %s: %w", job.id, err)
			job.status = StatusFailed
			job.err = hookErr
			job.result.Status = StatusFailed
			job.result.ErrMessage = hookErr.Error()
			job.mu.Unlock()

			var ignoreBeforeErr bool
			var afterErr error
			if p.opts.AfterProcess != nil {
				ignoreBeforeErr, afterErr = p.opts.AfterProcess(job.result)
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
					p.recordJobError(job, job.err)
				}
			}

			if afterErr == nil && !ignoreBeforeErr {
				p.recordJobError(job, job.err)
			}

			close(job.doneChan)
			p.wg.Done()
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
		if p.opts.AfterProcess != nil {
			ignoreEmptyErr, afterErr = p.opts.AfterProcess(job.result)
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
				p.recordJobError(job, job.err)
				}
				}

				if afterErr == nil && !ignoreEmptyErr {
				p.recordJobError(job, job.err)
				}

		close(job.doneChan)
		p.wg.Done()
		return
	}

	cmdCtx := p.ctx
	if job.cmd.Timeout > 0 {
		var cancel context.CancelFunc
		cmdCtx, cancel = context.WithTimeout(p.ctx, job.cmd.Timeout)
		job.cancelCmd = cancel
		defer cancel()
	}

	cmdName := job.cmd.Cmd[0]
	resolver := getProcResolver()
	isProc := resolver != nil && resolver.HasProc(cmdName)

	var osCmd *exec.Cmd
	if isProc {
		exePath, err := os.Executable()
		if err != nil {
			job.status = StatusFailed
			job.err = fmt.Errorf("failed to resolve executable path for virtual proc %s: %w", cmdName, err)
			job.result.Status = StatusFailed
			job.result.ErrMessage = job.err.Error()
			job.mu.Unlock()

			var ignoreErr bool
			var afterErr error
			if p.opts.AfterProcess != nil {
				ignoreErr, afterErr = p.opts.AfterProcess(job.result)
				if afterErr != nil {
					hookErr := fmt.Errorf("after process hook failed for command %s: %w", job.id, afterErr)
					job.mu.Lock()
					if !ignoreErr {
						job.err = fmt.Errorf("%w; %w", job.err, hookErr)
					} else {
						job.err = hookErr
					}
					job.result.ErrMessage = job.err.Error()
					job.mu.Unlock()
					p.recordJobError(job, job.err)
				}
			}

			if afterErr == nil && !ignoreErr {
				p.recordJobError(job, job.err)
			}

			close(job.doneChan)
			p.wg.Done()
			return
		}
		if absPath, err := filepath.Abs(exePath); err == nil {
			exePath = absPath
		}
		osCmd = exec.CommandContext(cmdCtx, exePath)
		osCmd.Args = append([]string{cmdName}, job.cmd.Cmd[1:]...)
	} else {
		osCmd = exec.CommandContext(cmdCtx, cmdName, job.cmd.Cmd[1:]...)
	}
	osCmd.Stdin = nil // explicitly disconnected to prevent race conditions & SIGTTIN

	if job.cmd.Dir != "" {
		osCmd.Dir = job.cmd.Dir
	}

	env := os.Environ()
	if len(job.cmd.Env) > 0 {
		env = append(env, job.cmd.Env...)
	}
	if isProc {
		env = append(env, EnvProc+"="+cmdName)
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

	p.mu.Lock()
	p.activeJobs[job.id] = job
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		delete(p.activeJobs, job.id)
		p.mu.Unlock()
		p.wg.Done()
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
		if p.opts.AfterProcess != nil {
			ignoreStartErr, afterErr = p.opts.AfterProcess(job.result)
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
				p.recordJobError(job, job.err)
			}
		}

		if afterErr == nil && !ignoreStartErr {
			p.recordJobError(job, job.err)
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
	} else if job.mustFail {
		if exitCode == 0 && waitErr == nil {
			status = StatusFailed
			finalErr = fmt.Errorf("command %s was expected to fail, but succeeded with exit code 0", job.id)
		} else if exitCode != 0 {
			status = StatusCompleted
			finalErr = nil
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
	if p.opts.AfterProcess != nil {
		ignoreProcessErr, afterErr = p.opts.AfterProcess(job.result)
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

			p.recordJobError(job, job.err)
		}
	}

	if job.err != nil && !ignoreProcessErr && afterErr == nil {
		p.recordJobError(job, job.err)
	}

	close(job.doneChan)
}

// Stop initiates graceful shutdown: stops dispatching pending jobs and sends SIGTERM to active jobs.
func (p *Pool) Stop() error {
	p.mu.Lock()
	if p.stopped || p.killed || p.closed {
		p.mu.Unlock()
		return nil
	}
	p.stopped = true
	active := make([]*Job, 0, len(p.activeJobs))
	for _, j := range p.activeJobs {
		active = append(active, j)
	}
	p.mu.Unlock()

	p.cancel()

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
func (p *Pool) Kill() error {
	p.mu.Lock()
	if p.killed || p.closed {
		p.mu.Unlock()
		return nil
	}
	p.killed = true
	active := make([]*Job, 0, len(p.activeJobs))
	for _, j := range p.activeJobs {
		active = append(active, j)
	}
	p.mu.Unlock()

	p.cancel()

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
func (p *Pool) Signal(sig os.Signal) error {
	p.mu.RLock()
	active := make([]*Job, 0, len(p.activeJobs))
	for _, j := range p.activeJobs {
		active = append(active, j)
	}
	p.mu.RUnlock()

	var firstErr error
	for _, j := range active {
		if err := j.Signal(sig); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Wait blocks until all jobs have completed or finished terminating.
func (p *Pool) Wait() error {
	p.wg.Wait()
	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.firstErrJob != nil && p.firstErrJob.IsIgnoreError() {
		return nil
	}
	return p.firstErr
}

// MustWait blocks until all jobs have completed or finished terminating.
// If any job encounters an unignored error, MustWait panics with that error.
// On success, it returns results for all tracked jobs in order of submission.
func (p *Pool) MustWait() []*CommandResult {
	must.Must(p.Wait())
	return p.Results()
}

// Close ensures defensive teardown: executes Kill() followed by Wait(). Implements io.Closer.
func (p *Pool) Close() error {
	p.closeOnce.Do(func() {
		_ = p.Kill()
		_ = p.Wait()
		p.mu.Lock()
		p.closed = true
		p.mu.Unlock()
	})
	return nil
}

// Results returns results for all tracked jobs in order of submission.
func (p *Pool) Results() []*CommandResult {
	p.mu.RLock()
	defer p.mu.RUnlock()

	res := make([]*CommandResult, 0, len(p.jobs))
	for _, j := range p.jobs {
		r, _ := j.Result()
		res = append(res, r)
	}
	return res
}
