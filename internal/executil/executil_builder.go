package executil

import (
	"context"
	"fmt"
	"strings"

	"github.com/infinity6-ai/execllel/must"
)

// Cmd initializes a new Command builder with the executable name and arguments.
func Cmd(name string, args ...string) *Command {
	return &Command{
		Command: name,
		Args:    args,
	}
}

// Dir sets the working directory for the command.
func (c *Command) Dir(dir string) *Command {
	c.Basedir = dir
	return c
}

// Env sets an environment variable for the process execution.
func (c *Command) Env(key, value string) *Command {
	if c.Envs == nil {
		c.Envs = make(map[string]string)
	}
	c.Envs[key] = value
	return c
}

// ShowCmd explicitly enables or disables printing the command line before execution.
func (c *Command) ShowCmd(show bool) *Command {
	c.ShowCommand = &show
	return c
}

// Silent disables printing the command line before execution even if EXECLLEL_SHOW_COMMANDS is set.
func (c *Command) Silent() *Command {
	return c.ShowCmd(false)
}

// Capture configures the command to capture both stdout and stderr in memory.
func (c *Command) Capture() *Command {
	c.CaptureStdout = true
	c.CaptureStderr = true
	return c
}

// CaptureStdoutOnly configures the command to capture stdout only.
func (c *Command) CaptureStdoutOnly() *Command {
	c.CaptureStdout = true
	return c
}

// CaptureStderrOnly configures the command to capture stderr only.
func (c *Command) CaptureStderrOnly() *Command {
	c.CaptureStderr = true
	return c
}

// Exec executes the command with the provided context.
func (c *Command) Exec(ctx context.Context) *Result {
	return Exec(ctx, c)
}

// Run executes the command using context.Background.
func (c *Command) Run() *Result {
	return Exec(context.Background(), c)
}

// StdoutString returns the captured stdout trimmed of surrounding whitespace.
func (r *Result) StdoutString() string {
	return strings.TrimSpace(string(r.Stdout))
}

// StderrString returns the captured stderr trimmed of surrounding whitespace.
func (r *Result) StderrString() string {
	return strings.TrimSpace(string(r.Stderr))
}

// IsSuccess returns true if the command finished with exit code 0 and no error.
func (r *Result) IsSuccess() bool {
	return r.Status == 0 && r.Err == nil
}

// Must panics if Err is non-nil.
func (r *Result) Must() *Result {
	must.Mustf(r.Err, "error executing %s", r.Command.Command)
	return r
}

// Success ensures the process finished with exit code 0, panicking if it did not.
func (r *Result) Success() *Result {
	r.Must()
	if r.Status != 0 {
		panic(fmt.Errorf("command %s exited with non-zero status: %d (err: %w)", r.Command.Command, r.Status, r.Err))
	}
	return r
}
