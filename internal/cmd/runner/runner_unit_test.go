package runner_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/internal/cmd/runner"
	"github.com/infinity6-ai/execllel/plannedllel"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestUnitRunner_AddExecutionFlags(t *testing.T) {
	cmd := &cobra.Command{Use: "test"}
	flags := &runner.ExecutionFlags{}
	runner.AddExecutionFlags(cmd, flags)

	require.NotNil(t, cmd.Flags().Lookup("max-procs"))
	require.Equal(t, "j", cmd.Flags().Lookup("max-procs").Shorthand)
	require.NotNil(t, cmd.Flags().Lookup("verbose"))
	require.Equal(t, "v", cmd.Flags().Lookup("verbose").Shorthand)
	require.NotNil(t, cmd.Flags().Lookup("results"))
	require.NotNil(t, cmd.Flags().Lookup("with-capture-prefix"))
	require.NotNil(t, cmd.Flags().Lookup("capture-max-line"))
	require.NotNil(t, cmd.Flags().Lookup("fast-fail"))
	require.NotNil(t, cmd.Flags().Lookup("color"))
}

func TestUnitRunner_ExecutePlan(t *testing.T) {
	type testScenario struct {
		plan          plannedllel.Plan
		flags         runner.ExecutionFlags
		wantOutput    string
		wantErrOutput string
		wantErr       bool
		errContains   string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		cmd := &cobra.Command{Use: "test"}
		var outBuf, errBuf bytes.Buffer
		cmd.SetOut(&outBuf)
		cmd.SetErr(&errBuf)

		err := runner.ExecutePlan(context.Background(), cmd, &s.plan, s.flags)
		if s.wantErr {
			require.Error(t, err)
			if s.errContains != "" {
				require.Contains(t, err.Error(), s.errContains)
			}
			return
		}
		require.NoError(t, err)
		if s.wantOutput != "" {
			require.Contains(t, outBuf.String(), s.wantOutput)
		}
		if s.wantErrOutput != "" {
			require.Contains(t, errBuf.String(), s.wantErrOutput)
		}
	}

	t.Run("Empty plan executes cleanly without error", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{},
		})
	})

	t.Run("Results flag to stdout outputs JSON results", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{
				Commands: []plannedllel.Command{
					{
						Command:      execpool.Command{ID: "cmd-1", Cmd: []string{"echo", "ok"}},
						Dependencies: []string{},
					},
				},
			},
			flags: runner.ExecutionFlags{
				Results: ":stdout",
			},
			wantOutput: `"id": "cmd-1"`,
		})
	})

	t.Run("Results flag to file destination writes output to disk", func(t *testing.T) {
		tmpDir := t.TempDir()
		outFile := filepath.Join(tmpDir, "results.json")
		check(t, testScenario{
			plan: plannedllel.Plan{
				Commands: []plannedllel.Command{
					{
						Command:      execpool.Command{ID: "disk-1", Cmd: []string{"echo", "disk"}},
						Dependencies: []string{},
					},
				},
			},
			flags: runner.ExecutionFlags{
				Results: outFile,
			},
		})
		content, err := os.ReadFile(outFile)
		require.NoError(t, err)
		require.Contains(t, string(content), `"id": "disk-1"`)
	})

	t.Run("With capture prefix tags output to stderr", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{
				Commands: []plannedllel.Command{
					{
						Command:      execpool.Command{ID: "c1", Cmd: []string{"echo", "hello"}},
						Dependencies: []string{},
					},
				},
			},
			flags: runner.ExecutionFlags{
				WithCapturePrefix: true,
			},
			wantErrOutput: "c1 1 - hello",
		})
	})
}
