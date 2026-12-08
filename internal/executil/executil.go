package executil

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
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
