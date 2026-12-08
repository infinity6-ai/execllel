package executil

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
)

// Command holds the specification for an external OS process.
type Command struct {
	Command       string
	Args          []string
	Envs          map[string]string
	Basedir       string
	CaptureStdout bool
	CaptureStderr bool
}

// Result holds the outcome of executing a Command.
type Result struct {
	Command *Command
	Status  int
	Stdout  []byte
	Stderr  []byte
	Err     error
}

// Exec executes the command synchronously using exec.CommandContext and returns the Result.
func Exec(ctx context.Context, cmd *Command) *Result {
	if ctx == nil {
		ctx = context.Background()
	}

	c := exec.CommandContext(ctx, cmd.Command, cmd.Args...)
	if len(cmd.Envs) > 0 {
		c.Env = os.Environ()
		for k, v := range cmd.Envs {
			c.Env = append(c.Env, k+"="+v)
		}
	}
	c.Dir = cmd.Basedir
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr

	var stdout, stderr bytes.Buffer
	if cmd.CaptureStdout {
		c.Stdout = &stdout
	}
	if cmd.CaptureStderr {
		c.Stderr = &stderr
	}

	ret := Result{
		Command: cmd,
		Status:  0,
	}

	err := c.Run()
	ret.Stdout = stdout.Bytes()
	ret.Stderr = stderr.Bytes()

	if err != nil {
		ret.Err = err
		ret.Status = -1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			ret.Status = exitErr.ExitCode()
			if ctx.Err() != nil {
				ret.Err = ctx.Err()
			}
		}
	}

	return &ret
}
