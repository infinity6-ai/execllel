package executil

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/infinity6-ai/execllel/must"
)

// Options configures command execution.
type Options struct {
	Dir  string
	Env  []string
	Name string
	Args []string
}

// Result holds the outcome of a command execution.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// Exec executes a command according to the given Options.
// If the process fails or exits with a non-zero code, an error is returned containing Stderr.
func Exec(opts Options) (*Result, error) {
	cmd := exec.Command(opts.Name, opts.Args...)
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	if len(opts.Env) > 0 {
		cmd.Env = opts.Env
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	err := cmd.Run()
	res := &Result{
		Stdout:   stdoutBuf.String(),
		Stderr:   stderrBuf.String(),
		ExitCode: 0,
	}

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = 1
		}
		trimmedErr := strings.TrimSpace(res.Stderr)
		if trimmedErr != "" {
			return res, fmt.Errorf("%s %s failed (exit %d): %s: %w", opts.Name, strings.Join(opts.Args, " "), res.ExitCode, trimmedErr, err)
		}
		return res, fmt.Errorf("%s %s failed (exit %d): %w", opts.Name, strings.Join(opts.Args, " "), res.ExitCode, err)
	}

	return res, nil
}

// Run executes name with args in dir, returning Result and error on non-zero exit code.
func Run(dir string, name string, args ...string) (*Result, error) {
	return Exec(Options{Dir: dir, Name: name, Args: args})
}

// Output executes name with args in dir and returns trimmed stdout.
// Returns an error if the command fails or exits non-zero.
func Output(dir string, name string, args ...string) (string, error) {
	res, err := Run(dir, name, args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Stdout), nil
}

// MustOutput executes name with args in dir and returns trimmed stdout, panicking on error.
func MustOutput(dir string, name string, args ...string) string {
	out, err := Output(dir, name, args...)
	must.Must(err)
	return out
}

// Success runs a command and returns true if it exited with code 0, false otherwise.
func Success(dir string, name string, args ...string) bool {
	_, err := Run(dir, name, args...)
	return err == nil
}
