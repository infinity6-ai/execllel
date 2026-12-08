package executil_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infinity6-ai/execllel/internal/executil"
	"github.com/stretchr/testify/require"
)

func TestUnitExecutil(t *testing.T) {
	t.Run("Exec successful command returns stdout and exit code 0", func(t *testing.T) {
		res, err := executil.Exec(executil.Options{
			Name: "echo",
			Args: []string{"hello world"},
		})
		require.NoError(t, err)
		require.Equal(t, 0, res.ExitCode)
		require.Contains(t, res.Stdout, "hello world")
	})

	t.Run("Exec failing command captures stderr and returns error", func(t *testing.T) {
		res, err := executil.Exec(executil.Options{
			Name: "sh",
			Args: []string{"-c", "echo 'something went wrong' >&2; exit 42"},
		})
		require.Error(t, err)
		require.Equal(t, 42, res.ExitCode)
		require.Contains(t, res.Stderr, "something went wrong")
		require.Contains(t, err.Error(), "exit 42")
		require.Contains(t, err.Error(), "something went wrong")
	})

	t.Run("Run respects directory setting", func(t *testing.T) {
		tempDir := t.TempDir()
		markerFile := filepath.Join(tempDir, "marker.txt")
		require.NoError(t, os.WriteFile(markerFile, []byte("ok"), 0o644))

		res, err := executil.Run(tempDir, "ls")
		require.NoError(t, err)
		require.Contains(t, res.Stdout, "marker.txt")
	})

	t.Run("Exec respects custom environment variables", func(t *testing.T) {
		res, err := executil.Exec(executil.Options{
			Name: "sh",
			Args: []string{"-c", "echo $MY_CUSTOM_VAR"},
			Env:  append(os.Environ(), "MY_CUSTOM_VAR=gemini_test_value"),
		})
		require.NoError(t, err)
		require.Contains(t, res.Stdout, "gemini_test_value")
	})

	t.Run("Output returns trimmed stdout on success", func(t *testing.T) {
		out, err := executil.Output("", "echo", "   trimmed text   ")
		require.NoError(t, err)
		require.Equal(t, "trimmed text", out)
	})

	t.Run("Output returns error on command failure", func(t *testing.T) {
		_, err := executil.Output("", "sh", "-c", "echo 'fatal error' >&2; exit 1")
		require.Error(t, err)
		require.Contains(t, err.Error(), "fatal error")
	})

	t.Run("MustOutput returns trimmed stdout on success", func(t *testing.T) {
		out := executil.MustOutput("", "echo", "must text")
		require.Equal(t, "must text", out)
	})

	t.Run("MustOutput panics on command failure", func(t *testing.T) {
		require.Panics(t, func() {
			executil.MustOutput("", "false")
		})
	})

	t.Run("Success returns true on exit code 0 and false on non-zero", func(t *testing.T) {
		require.True(t, executil.Success("", "true"))
		require.False(t, executil.Success("", "false"))
	})
}
