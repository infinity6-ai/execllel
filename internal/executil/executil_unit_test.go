package executil_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"testing"
	"time"

	"github.com/infinity6-ai/execllel/internal/executil"
	"github.com/stretchr/testify/require"
)

func captureStderr(fn func()) string {
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		return ""
	}
	os.Stderr = w

	fn()

	_ = w.Close()
	os.Stderr = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String()
}

func TestUnitExecutil_Command(t *testing.T) {
	t.Run("Execute successful command and capture stdout", func(t *testing.T) {
		res := executil.Cmd("echo", "hello world").
			CaptureStdoutOnly().
			Run()

		require.True(t, res.IsSuccess())
		require.Equal(t, 0, res.Status)
		require.NoError(t, res.Err)
		require.Equal(t, "hello world", res.StdoutString())
	})

	t.Run("Set working directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		res := executil.Cmd("pwd").
			Dir(tmpDir).
			CaptureStdoutOnly().
			Run()

		require.True(t, res.IsSuccess())
		// Resolve symlinks if any (macOS /var -> /private/var)
		actualDir, err := os.Readlink(tmpDir)
		if err != nil {
			actualDir = tmpDir
		}
		require.Contains(t, res.StdoutString(), actualDir)
	})

	t.Run("Set environment variable", func(t *testing.T) {
		res := executil.Cmd("sh", "-c", "echo $TEST_EXECUTIL_VAR").
			Env("TEST_EXECUTIL_VAR", "injected_value").
			CaptureStdoutOnly().
			Run()

		require.True(t, res.IsSuccess())
		require.Equal(t, "injected_value", res.StdoutString())
	})

	t.Run("Capture stderr and non-zero exit code", func(t *testing.T) {
		res := executil.Cmd("sh", "-c", "echo 'failed task' >&2; exit 42").
			Capture().
			Run()

		require.False(t, res.IsSuccess())
		require.Equal(t, 42, res.Status)
		require.Equal(t, "failed task", res.StderrString())
	})

	t.Run("Context cancellation propagates error", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		res := executil.Cmd("sleep", "2").Exec(ctx)
		require.False(t, res.IsSuccess())
		require.Error(t, res.Err)
	})

	t.Run("Success panics on non-zero exit code", func(t *testing.T) {
		res := executil.Cmd("sh", "-c", "exit 1").Run()
		require.Panics(t, func() {
			res.Success()
		})
	})

	t.Run("Success returns result on exit zero", func(t *testing.T) {
		res := executil.Cmd("echo", "ok").Run()
		require.NotPanics(t, func() {
			ret := res.Success()
			require.Equal(t, res, ret)
		})
	})

	t.Run("Must panics on command not found", func(t *testing.T) {
		res := executil.Cmd("non_existent_binary_xyz_123").Run()
		require.Panics(t, func() {
			res.Must()
		})
	})

	t.Run("ShowCmd prints command to stderr", func(t *testing.T) {
		t.Setenv(executil.EnvShowCommands, "")
		out := captureStderr(func() {
			executil.Cmd("echo", "visible").ShowCmd(true).Run()
		})
		require.Contains(t, out, "+ echo visible\n")
	})

	t.Run("EnvShowCommands automatically enables command printing", func(t *testing.T) {
		t.Setenv(executil.EnvShowCommands, "1")
		out := captureStderr(func() {
			executil.Cmd("echo", "auto-visible").Run()
		})
		require.Contains(t, out, "+ echo auto-visible\n")
	})

	t.Run("Silent suppresses command printing even if EnvShowCommands is active", func(t *testing.T) {
		t.Setenv(executil.EnvShowCommands, "1")
		out := captureStderr(func() {
			executil.Cmd("echo", "hidden").Silent().Run()
		})
		require.NotContains(t, out, "+ echo hidden")
	})
}
