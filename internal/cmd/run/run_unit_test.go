package run_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/infinity6-ai/execllel/internal/cmd/run"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestUnitRun_NewCommand(t *testing.T) {
	ctx := context.Background()
	cmd := run.NewCommand(ctx)

	require.NotNil(t, cmd)
	require.Equal(t, "run <plan.json | ->", cmd.Use)

	maxProcsFlag := cmd.Flags().Lookup("max-procs")
	require.NotNil(t, maxProcsFlag)
	require.Equal(t, "j", maxProcsFlag.Shorthand)

	resultsFlag := cmd.Flags().Lookup("results")
	require.NotNil(t, resultsFlag)
	require.Equal(t, "", resultsFlag.DefValue)

	withCapturePrefixFlag := cmd.Flags().Lookup("with-capture-prefix")
	require.NotNil(t, withCapturePrefixFlag)
	require.Equal(t, "false", withCapturePrefixFlag.DefValue)

	captureMaxLineFlag := cmd.Flags().Lookup("capture-max-line")
	require.NotNil(t, captureMaxLineFlag)
	require.Equal(t, "0", captureMaxLineFlag.DefValue)

	fastFailFlag := cmd.Flags().Lookup("fast-fail")
	require.NotNil(t, fastFailFlag)
	require.Equal(t, "false", fastFailFlag.DefValue)
}

func TestUnitRun_Execute(t *testing.T) {
	type testScenario struct {
		args          []string
		stdinInput    string
		wantOutput    string
		wantErrOutput string
		wantErrLines  []string
		wantErr       bool
		errContains   string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		ctx := context.Background()
		rootCmd := &cobra.Command{Use: "execllel"}
		run.Prepare(ctx, rootCmd)

		var outBuf, errBuf bytes.Buffer
		rootCmd.SetOut(&outBuf)
		rootCmd.SetErr(&errBuf)
		if s.stdinInput != "" {
			rootCmd.SetIn(strings.NewReader(s.stdinInput))
		}
		rootCmd.SetArgs(append([]string{"run"}, s.args...))

		err := rootCmd.ExecuteContext(ctx)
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
		for _, line := range s.wantErrLines {
			require.Contains(t, errBuf.String(), line)
		}
	}

	t.Run("Valid plan executes via stdin", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "c1", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "internal-run-ok"]}}
			]
		}`
		check(t, testScenario{
			args:       []string{"-"},
			stdinInput: validPlan,
			wantOutput: "internal-run-ok",
		})
	})

	t.Run("Results flag to stdout produces json output", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "j1", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "json-test"]}}
			]
		}`
		check(t, testScenario{
			args:       []string{"--results", ":stdout", "-"},
			stdinInput: validPlan,
			wantOutput: `"id": "j1"`,
		})
	})

	t.Run("Results flag to stderr produces json on stderr", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "err-j1", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "stderr-json-test"]}}
			]
		}`
		check(t, testScenario{
			args:          []string{"--results", ":stderr", "-"},
			stdinInput:    validPlan,
			wantErrOutput: `"id": "err-j1"`,
		})
	})

	t.Run("Results flag to file destination writes json to disk", func(t *testing.T) {
		tmpDir := t.TempDir()
		outFile := filepath.Join(tmpDir, "results.json")
		validPlan := `{
			"commands": [
				{"command": {"id": "file-j1", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "file-test"]}}
			]
		}`
		check(t, testScenario{
			args:       []string{"--results", outFile, "-"},
			stdinInput: validPlan,
		})
		content, err := os.ReadFile(outFile)
		require.NoError(t, err)
		require.Contains(t, string(content), `"id": "file-j1"`)
	})

	t.Run("Invalid json input returns error", func(t *testing.T) {
		check(t, testScenario{
			args:        []string{"-"},
			stdinInput:  `invalid-json`,
			wantErr:     true,
			errContains: "invalid plan format",
		})
	})

	t.Run("Missing required argument returns error", func(t *testing.T) {
		check(t, testScenario{
			args:        []string{},
			wantErr:     true,
			errContains: "accepts 1 arg(s), received 0",
		})
	})

	t.Run("Missing plan on stdin returns error", func(t *testing.T) {
		check(t, testScenario{
			args:        []string{"-"},
			stdinInput:  "",
			wantErr:     true,
			errContains: "no plan provided via stdin",
		})
	})

	t.Run("With capture prefix streams line tags to stderr", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "p1", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "captured-line"]}}
			]
		}`
		check(t, testScenario{
			args:          []string{"--with-capture-prefix", "-"},
			stdinInput:    validPlan,
			wantErrOutput: "p1 1 - captured-line",
		})
	})

	t.Run("With capture prefix tags both stdout and stderr with :1 and :2 markers", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "p2", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "stream", "--stdout", "from-out", "--stderr", "from-err"]}}
			]
		}`
		check(t, testScenario{
			args:         []string{"--with-capture-prefix", "-"},
			stdinInput:   validPlan,
			wantErrLines: []string{"p2 1 - from-out", "p2 2 - from-err"},
		})
	})

	t.Run("With capture prefix aligns IDs to max length", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "short", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "msg1"]}},
				{"command": {"id": "very-long-id", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "msg2"]}}
			]
		}`
		check(t, testScenario{
			args:         []string{"--with-capture-prefix", "-"},
			stdinInput:   validPlan,
			wantErrLines: []string{"short        1 - msg1", "very-long-id 1 - msg2"},
		})
	})

	t.Run("Capture max line splits long lines into incomplete chunks with plus sign", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "chunk1", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "ABCDEFGHIJK"]}}
			]
		}`
		check(t, testScenario{
			args:          []string{"--with-capture-prefix", "--capture-max-line", "4", "-"},
			stdinInput:    validPlan,
			wantErrOutput: "chunk1 1 + ABCD",
		})
	})

	t.Run("Verbose flag outputs execution summary to stderr in padded format", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "v-step", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "v-out"]}}
			]
		}`
		check(t, testScenario{
			args:         []string{"-v", "-"},
			stdinInput:   validPlan,
			wantOutput:   "v-out",
			wantErrLines: []string{"v-step * * started", "v-step * * completed (exit: 0,"},
		})
	})

	t.Run("Fast-fail flag skips subsequent commands on failure", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "f1", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "exit", "1"]}},
				{"command": {"id": "f2", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "echo", "should-not-run"]}}
			]
		}`
		check(t, testScenario{
			args:         []string{"--fast-fail", "-v", "-"},
			stdinInput:   validPlan,
			wantErr:      true,
			wantErrLines: []string{"f2 * * skipped"},
		})
	})

	t.Run("Verbose mode logs signal in command summary when terminated by timeout", func(t *testing.T) {
		validPlan := `{
			"commands": [
				{"command": {"id": "sleep-step", "cmd": ["go", "run", "github.com/infinity6-ai/execllel/sample", "sleep", "5s"]}}
			]
		}`
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()

		rootCmd := &cobra.Command{Use: "execllel"}
		run.Prepare(ctx, rootCmd)

		var outBuf, errBuf bytes.Buffer
		rootCmd.SetOut(&outBuf)
		rootCmd.SetErr(&errBuf)
		rootCmd.SetIn(strings.NewReader(validPlan))
		rootCmd.SetArgs([]string{"run", "-v", "-"})

		err := rootCmd.ExecuteContext(ctx)
		require.Error(t, err)
		require.Contains(t, errBuf.String(), "sleep-step * *")
		require.Contains(t, errBuf.String(), "signal: killed")
	})
}
