package executil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/infinity6-ai/execllel/must"
)

type Command struct {
	Command       string
	Args          []string
	Envs          map[string]string
	Basedir       string
	CaptureStdout bool
	CaptureStderr bool
}

type Result struct {
	Command *Command
	Status  int
	Stdout  []byte
	Stderr  []byte
	Err     error
}

func (r *Result) Must() *Result {
	must.Mustf(r.Err, "error excuting program")
	return r
}

func (r *Result) Success() *Result {
	if r.Status != 0 {
		panic(fmt.Errorf("exit code is not zero: %d, err: %w", r.Status, r.Err))
	}
}

func Exec(ctx context.Context, cmd *Command) *Result {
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
		Status:  -1,
	}

	err := c.Run()
	ret.Stdout = stdout.Bytes()
	ret.Stderr = stderr.Bytes()

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			ret.Status = exitErr.ExitCode()
			if ctx.Err() != nil {
				ret.Err = ctx.Err()
			}
		} else {
			ret.Err = err
		}
	}

	return &ret
}
