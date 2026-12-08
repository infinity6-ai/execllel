package executil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// EnvShowCommands is the environment variable used by execllel to enable printing command lines.
const EnvShowCommands = "EXECLLEL_SHOW_COMMANDS"

// Command holds the specification for an external OS process.
type Command struct {
	Command       string
	Args          []string
	Envs          map[string]string
	Basedir       string
	CaptureStdout bool
	CaptureStderr bool
	ShowCommand   *bool
}

// Result holds the outcome of executing a Command.
type Result struct {
	Command *Command
	Status  int
	Stdout  []byte
	Stderr  []byte
	Err     error
}

func (c *Command) shouldShowCommand() bool {
	if c.ShowCommand != nil {
		return *c.ShowCommand
	}
	switch strings.ToLower(os.Getenv(EnvShowCommands)) {
	case "1", "t", "true", "yes", "y", "on":
		return true
	}
	return false
}

// Exec executes the command synchronously using exec.CommandContext and returns the Result.
func Exec(ctx context.Context, cmd *Command) *Result {
	if ctx == nil {
		ctx = context.Background()
	}

	if cmd.shouldShowCommand() {
		parts := append([]string{cmd.Command}, cmd.Args...)
		fmt.Fprintf(os.Stderr, "+ %s\n", strings.Join(parts, " "))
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
