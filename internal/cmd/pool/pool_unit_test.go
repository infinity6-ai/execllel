package pool_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/infinity6-ai/execllel/internal/cmd/pool"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

var (
	sampleBinOnce sync.Once
	sampleBinPath string
)

func getSampleBin(t *testing.T) string {
	sampleBinOnce.Do(func() {
		tmpDir, err := os.MkdirTemp("", "pool_sample_*")
		require.NoError(t, err)
		bin := filepath.Join(tmpDir, "sample")
		cmd := exec.Command("go", "build", "-o", bin, "github.com/infinity6-ai/execllel/sample")
		require.NoError(t, cmd.Run())
		sampleBinPath = bin
	})
	return sampleBinPath
}

func TestUnitPool_NewCommand(t *testing.T) {
	ctx := context.Background()
	cmd := pool.NewCommand(ctx)

	require.NotNil(t, cmd)
	require.Equal(t, "pool [flags] <inputs.txt | -> [-- <command...>]", cmd.Use)

	cmdFlag := cmd.Flags().Lookup("cmd")
	require.NotNil(t, cmdFlag)
	require.Equal(t, "", cmdFlag.DefValue)

	placeholderFlag := cmd.Flags().Lookup("placeholder")
	require.NotNil(t, placeholderFlag)
	require.Equal(t, "I", placeholderFlag.Shorthand)
	require.Equal(t, ":execllel", placeholderFlag.DefValue)

	baseDirFlag := cmd.Flags().Lookup("base-dir")
	require.NotNil(t, baseDirFlag)
	require.Equal(t, "C", baseDirFlag.Shorthand)

	envFlag := cmd.Flags().Lookup("env")
	require.NotNil(t, envFlag)

	timeoutFlag := cmd.Flags().Lookup("timeout")
	require.NotNil(t, timeoutFlag)

	ignoreErrorFlag := cmd.Flags().Lookup("ignore-error")
	require.NotNil(t, ignoreErrorFlag)
	require.Equal(t, "false", ignoreErrorFlag.DefValue)

	keepEmptyFlag := cmd.Flags().Lookup("keep-empty")
	require.NotNil(t, keepEmptyFlag)
	require.Equal(t, "false", keepEmptyFlag.DefValue)

	maxProcsFlag := cmd.Flags().Lookup("max-procs")
	require.NotNil(t, maxProcsFlag)
	require.Equal(t, "j", maxProcsFlag.Shorthand)

	verboseFlag := cmd.Flags().Lookup("verbose")
	require.NotNil(t, verboseFlag)
	require.Equal(t, "v", verboseFlag.Shorthand)

	resultsFlag := cmd.Flags().Lookup("results")
	require.NotNil(t, resultsFlag)

	withCapturePrefixFlag := cmd.Flags().Lookup("with-capture-prefix")
	require.NotNil(t, withCapturePrefixFlag)

	captureMaxLineFlag := cmd.Flags().Lookup("capture-max-line")
	require.NotNil(t, captureMaxLineFlag)

	fastFailFlag := cmd.Flags().Lookup("fast-fail")
	require.NotNil(t, fastFailFlag)
}

func TestUnitPool_Helpers(t *testing.T) {
	type parseScenario struct {
		input       string
		want        []string
		wantErr     bool
		errContains string
	}

	checkParse := func(t *testing.T, s parseScenario) {
		t.Helper()
		got, err := pool.ParseCommandTemplate(s.input)
		if s.wantErr {
			require.Error(t, err)
			if s.errContains != "" {
				require.Contains(t, err.Error(), s.errContains)
			}
			return
		}
		require.NoError(t, err)
		require.Equal(t, s.want, got)
	}

	t.Run("Parse JSON array command template", func(t *testing.T) {
		checkParse(t, parseScenario{
			input: `["echo", "prefix", ":execllel", "suffix"]`,
			want:  []string{"echo", "prefix", ":execllel", "suffix"},
		})
	})

	t.Run("Parse space-separated command template", func(t *testing.T) {
		checkParse(t, parseScenario{
			input: `echo prefix :execllel suffix`,
			want:  []string{"echo", "prefix", ":execllel", "suffix"},
		})
	})

	t.Run("Parse quoted words in command template", func(t *testing.T) {
		checkParse(t, parseScenario{
			input: `echo "hello world" 'single quoted' :execllel`,
			want:  []string{"echo", "hello world", "single quoted", ":execllel"},
		})
	})

	t.Run("Parse empty command template returns error", func(t *testing.T) {
		checkParse(t, parseScenario{
			input:       "   ",
			wantErr:     true,
			errContains: "cannot be empty",
		})
	})

	t.Run("Parse invalid JSON array returns error", func(t *testing.T) {
		checkParse(t, parseScenario{
			input:       `["unclosed json`,
			wantErr:     true,
			errContains: "invalid json command array",
		})
	})

	t.Run("Parse unclosed quote returns error", func(t *testing.T) {
		checkParse(t, parseScenario{
			input:       `echo "unclosed quote`,
			wantErr:     true,
			errContains: "unclosed quote",
		})
	})

	type buildScenario struct {
		template    []string
		placeholder string
		line        string
		want        []string
	}

	checkBuild := func(t *testing.T, s buildScenario) {
		t.Helper()
		got := pool.BuildCommandArgs(s.template, s.placeholder, s.line)
		require.Equal(t, s.want, got)
	}

	t.Run("BuildCommandArgs replaces placeholder in middle argument", func(t *testing.T) {
		checkBuild(t, buildScenario{
			template:    []string{"echo", "prefix", ":execllel", "suffix"},
			placeholder: ":execllel",
			line:        "dynamic-val",
			want:        []string{"echo", "prefix", "dynamic-val", "suffix"},
		})
	})

	t.Run("BuildCommandArgs replaces custom placeholder", func(t *testing.T) {
		checkBuild(t, buildScenario{
			template:    []string{"curl", "-s", "https://example.com/{}"},
			placeholder: "{}",
			line:        "endpoint",
			want:        []string{"curl", "-s", "https://example.com/endpoint"},
		})
	})

	t.Run("BuildCommandArgs appends line when placeholder omitted", func(t *testing.T) {
		checkBuild(t, buildScenario{
			template:    []string{"echo", "prefix"},
			placeholder: ":execllel",
			line:        "appended-item",
			want:        []string{"echo", "prefix", "appended-item"},
		})
	})
}

func TestUnitPool_Execute(t *testing.T) {
	sampleBin := getSampleBin(t)

	type testScenario struct {
		args            []string
		stdinInput      string
		inputFileData   string
		wantOutput      string
		wantOutputLines []string
		wantErrOutput   string
		wantErrLines    []string
		wantErr         bool
		errContains     string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		ctx := context.Background()
		rootCmd := &cobra.Command{Use: "execllel"}
		pool.Prepare(ctx, rootCmd)

		var outBuf, errBuf bytes.Buffer
		rootCmd.SetOut(&outBuf)
		rootCmd.SetErr(&errBuf)

		var inputArg string
		if s.inputFileData != "" {
			tmpFile := filepath.Join(t.TempDir(), "inputs.txt")
			require.NoError(t, os.WriteFile(tmpFile, []byte(s.inputFileData), 0644))
			inputArg = tmpFile
		} else if s.stdinInput != "" {
			rootCmd.SetIn(strings.NewReader(s.stdinInput))
			inputArg = "-"
		}

		callArgs := append([]string{"pool"}, s.args...)
		if inputArg != "" {
			callArgs = append(callArgs, inputArg)
		}

		rootCmd.SetArgs(callArgs)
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
		for _, line := range s.wantOutputLines {
			require.Contains(t, outBuf.String(), line)
		}
		if s.wantErrOutput != "" {
			require.Contains(t, errBuf.String(), s.wantErrOutput)
		}
		for _, line := range s.wantErrLines {
			require.Contains(t, errBuf.String(), line)
		}
	}

	t.Run("JSON array cmd template with :execllel placeholder from stdin", func(t *testing.T) {
		jsonCmd, err := json.Marshal([]string{sampleBin, "echo", "prefix", ":execllel", "suffix"})
		require.NoError(t, err)

		check(t, testScenario{
			args:            []string{"--cmd", string(jsonCmd)},
			stdinInput:      "item-alpha\nitem-beta\n",
			wantOutputLines: []string{"prefix item-alpha suffix", "prefix item-beta suffix"},
		})
	})

	t.Run("Space-separated cmd template with :execllel placeholder from stdin", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo prefix :execllel suffix", sampleBin)
		check(t, testScenario{
			args:       []string{"--cmd", cmdStr},
			stdinInput: "single-item\n",
			wantOutput: "prefix single-item suffix\n",
		})
	})

	t.Run("Command without placeholder appends input line at end", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo appended", sampleBin)
		check(t, testScenario{
			args:       []string{"--cmd", cmdStr},
			stdinInput: "tail-item\n",
			wantOutput: "appended tail-item\n",
		})
	})

	t.Run("Custom placeholder replaces token correctly", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo token-{}", sampleBin)
		check(t, testScenario{
			args:       []string{"--cmd", cmdStr, "-I", "{}"},
			stdinInput: "custom\n",
			wantOutput: "token-custom\n",
		})
	})

	t.Run("Input from file executes all lines", func(t *testing.T) {
		jsonCmd, err := json.Marshal([]string{sampleBin, "echo", "file-:execllel"})
		require.NoError(t, err)

		check(t, testScenario{
			args:            []string{"--cmd", string(jsonCmd)},
			inputFileData:   "line1\nline2\nline3\n",
			wantOutputLines: []string{"file-line1", "file-line2", "file-line3"},
		})
	})

	t.Run("Results flag to stdout outputs JSON array", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo res", sampleBin)
		check(t, testScenario{
			args:       []string{"--cmd", cmdStr, "--results", ":stdout"},
			stdinInput: "val1\n",
			wantOutput: `"status": "completed"`,
		})
	})

	t.Run("Results flag to stderr outputs JSON array", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo err-res", sampleBin)
		check(t, testScenario{
			args:          []string{"--cmd", cmdStr, "--results", ":stderr"},
			stdinInput:    "val2\n",
			wantErrOutput: `"status": "completed"`,
		})
	})

	t.Run("Results flag to file destination writes results to disk", func(t *testing.T) {
		tmpDir := t.TempDir()
		outFile := filepath.Join(tmpDir, "results.json")
		cmdStr := fmt.Sprintf("%s echo file-res", sampleBin)

		check(t, testScenario{
			args:       []string{"--cmd", cmdStr, "--results", outFile},
			stdinInput: "val3\n",
		})

		content, err := os.ReadFile(outFile)
		require.NoError(t, err)
		require.Contains(t, string(content), `"status": "completed"`)
	})

	t.Run("With capture prefix streams line tags to stderr", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo captured", sampleBin)
		check(t, testScenario{
			args:          []string{"--cmd", cmdStr, "--with-capture-prefix"},
			stdinInput:    "prefix-val\n",
			wantErrOutput: "1 1 - captured prefix-val",
		})
	})

	t.Run("Verbose flag outputs execution summary to stderr", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo verbose", sampleBin)
		check(t, testScenario{
			args:         []string{"--cmd", cmdStr, "-v"},
			stdinInput:   "val\n",
			wantErrLines: []string{"* * started", "* * completed"},
		})
	})

	t.Run("Fast-fail flag stops scheduling subsequent commands on error", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s exit :execllel", sampleBin)
		check(t, testScenario{
			args:        []string{"--cmd", cmdStr, "-j", "1", "--fast-fail"},
			stdinInput:  "1\n0\n",
			wantErr:     true,
			errContains: "execution failed",
		})
	})

	t.Run("Ignore-error flag allows continuing despite child error", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s exit :execllel", sampleBin)
		check(t, testScenario{
			args:       []string{"--cmd", cmdStr, "--ignore-error"},
			stdinInput: "1\n",
			wantErr:    false,
		})
	})

	t.Run("Missing required argument returns error", func(t *testing.T) {
		check(t, testScenario{
			args:        []string{"--cmd", "echo test"},
			wantErr:     true,
			errContains: "accepts 1 arg(s), received 0",
		})
	})

	t.Run("Missing inputs on stdin returns error", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo test", sampleBin)
		check(t, testScenario{
			args:        []string{"--cmd", cmdStr, "-"},
			stdinInput:  "",
			wantErr:     true,
			errContains: "no inputs provided via stdin",
		})
	})

	t.Run("Empty input file returns error", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo test", sampleBin)
		tmpFile := filepath.Join(t.TempDir(), "empty.txt")
		require.NoError(t, os.WriteFile(tmpFile, []byte(""), 0644))

		check(t, testScenario{
			args:        []string{"--cmd", cmdStr, tmpFile},
			wantErr:     true,
			errContains: "no inputs found in file",
		})
	})

	t.Run("Non-existent input file returns error", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo test", sampleBin)
		check(t, testScenario{
			args:        []string{"--cmd", cmdStr, "/path/to/nonexistent/file.txt"},
			wantErr:     true,
			errContains: "failed to open input file",
		})
	})

	t.Run("Empty lines are skipped by default", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo :execllel", sampleBin)
		check(t, testScenario{
			args:            []string{"--cmd", cmdStr},
			stdinInput:      "val1\n\n\nval2\n",
			wantOutputLines: []string{"val1", "val2"},
		})
	})

	t.Run("Keep-empty flag preserves empty lines", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s echo prefix-:execllel-suffix", sampleBin)
		check(t, testScenario{
			args:            []string{"--cmd", cmdStr, "--keep-empty"},
			stdinInput:      "val1\n\nval2\n",
			wantOutputLines: []string{"prefix-val1-suffix", "prefix--suffix", "prefix-val2-suffix"},
		})
	})

	t.Run("Timeout flag terminates command exceeding duration", func(t *testing.T) {
		cmdStr := fmt.Sprintf("%s sleep 5s", sampleBin)
		start := time.Now()
		check(t, testScenario{
			args:        []string{"--cmd", cmdStr, "--timeout", "100ms"},
			stdinInput:  "ignored\n",
			wantErr:     true,
			errContains: "execution failed",
		})
		require.Less(t, time.Since(start), 3*time.Second)
	})
}
