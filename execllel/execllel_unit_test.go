package execllel_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/execllel"
	"github.com/stretchr/testify/require"
)

var (
	sampleBinOnce sync.Once
	sampleBinPath string
	sampleBinErr  error
)

func getSampleBin(t *testing.T) string {
	t.Helper()
	sampleBinOnce.Do(func() {
		tmpDir, err := os.MkdirTemp("", "execllel-sample-*")
		if err != nil {
			sampleBinErr = err
			return
		}
		binPath := filepath.Join(tmpDir, "sample")
		cmd := exec.Command("go", "build", "-o", binPath, "github.com/infinity6-ai/execllel/sample")
		if out, err := cmd.CombinedOutput(); err != nil {
			sampleBinErr = fmt.Errorf("failed to build sample: %s: %w", string(out), err)
			return
		}
		sampleBinPath = binPath
	})
	require.NoError(t, sampleBinErr)
	return sampleBinPath
}

func sampleCmd(t *testing.T, args ...string) []string {
	t.Helper()
	return append([]string{getSampleBin(t)}, args...)
}

func TestUnitExecllel_RunnerBasic(t *testing.T) {
	type testScenario struct {
		args        []string
		wantExit    int
		wantErr     bool
		wantOutput  string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var outBuf bytes.Buffer
		runner := execllel.New(t.Context(), execllel.Options{
			BeforeProcess: func(cmd *execpool.Command) error {
				cmd.Stdout = &outBuf
				return nil
			},
		})
		defer func() { _ = runner.Close() }()

		job := runner.Run(getSampleBin(t), s.args...)
		err := job.Wait()
		if s.wantErr {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}

		res, resErr := job.Result()
		if s.wantErr {
			require.Error(t, resErr)
		} else {
			require.NoError(t, resErr)
		}
		require.NotNil(t, res)
		require.NotNil(t, res.ExitCode)
		require.Equal(t, s.wantExit, *res.ExitCode)

		if s.wantOutput != "" {
			require.Contains(t, outBuf.String(), s.wantOutput)
		}
	}

	t.Run("Successful run executes command and captures output", func(t *testing.T) {
		check(t, testScenario{
			args:       []string{"echo", "runner-works"},
			wantExit:   0,
			wantErr:    false,
			wantOutput: "runner-works",
		})
	})

	t.Run("Failing command returns non-zero exit code", func(t *testing.T) {
		check(t, testScenario{
			args:     []string{"exit", "12"},
			wantExit: 12,
			wantErr:  true,
		})
	})
}

func TestUnitExecllel_RunnerPrefixedOutput(t *testing.T) {
	type testScenario struct {
		cmd1Args   []string
		cmd2Args   []string
		wantLines  []string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var logBuf bytes.Buffer

		runner := execllel.New(t.Context(), execllel.Options{
			PrefixedOutput: true,
			Output:         &logBuf,
			IDWidth:        6,
		})
		defer func() { _ = runner.Close() }()

		j1 := runner.Push(execpool.Command{
			ID:  "task-a",
			Cmd: sampleCmd(t, s.cmd1Args...),
		})
		j2 := runner.Push(execpool.Command{
			ID:  "task-b",
			Cmd: sampleCmd(t, s.cmd2Args...),
		})

		require.NoError(t, j1.Wait())
		require.NoError(t, j2.Wait())
		require.NoError(t, runner.Close())

		out := logBuf.String()
		for _, want := range s.wantLines {
			require.Contains(t, out, want)
		}
	}

	t.Run("Automatically prefixes concurrent lines with ID tags", func(t *testing.T) {
		check(t, testScenario{
			cmd1Args:  []string{"echo", "hello-from-a"},
			cmd2Args:  []string{"echo", "hello-from-b"},
			wantLines: []string{"task-a 1 - hello-from-a", "task-b 1 - hello-from-b"},
		})
	})
}

func TestUnitExecllel_PrefixedConstructor(t *testing.T) {
	type testScenario struct {
		name       string
		opts       execllel.Options
		jobID      string
		cmdArgs    []string
		wantPrefix string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var errBuf bytes.Buffer
		s.opts.Stderr = &errBuf

		runner := execllel.Prefixed(t.Context(), s.opts)
		defer func() { _ = runner.Close() }()

		require.NotNil(t, runner.Capture())

		job := runner.Push(execpool.Command{
			ID:  s.jobID,
			Cmd: sampleCmd(t, s.cmdArgs...),
		})
		require.NoError(t, job.Wait())
		require.NoError(t, runner.Close())

		require.Contains(t, errBuf.String(), s.wantPrefix)
		require.Contains(t, errBuf.String(), s.jobID+" * * started")
		require.Contains(t, errBuf.String(), s.jobID+" * * completed (exit: 0,")
	}

	t.Run("Prefixed constructor enables capture, lifecycle logs, and defaults to stderr", func(t *testing.T) {
		check(t, testScenario{
			jobID:      "test-pref",
			cmdArgs:    []string{"echo", "prefixed-stream"},
			wantPrefix: "test-pref 1 - prefixed-stream",
		})
	})

	t.Run("SuppressLifecycleLog disables start and completed lines", func(t *testing.T) {
		var errBuf bytes.Buffer
		runner := execllel.Prefixed(t.Context(), execllel.Options{
			Stderr:               &errBuf,
			SuppressLifecycleLog: true,
		})
		defer func() { _ = runner.Close() }()

		job := runner.Cmd("id:suppress-test", sampleCmd(t, "echo", "only-stream")...)
		require.NoError(t, job.Wait())
		require.NoError(t, runner.Close())

		require.Contains(t, errBuf.String(), "suppress-test 1 - only-stream")
		require.NotContains(t, errBuf.String(), "suppress-test * * started")
		require.NotContains(t, errBuf.String(), "suppress-test * * completed")
	})
}

func TestUnitExecllel_RunnerMustWait(t *testing.T) {
	type testScenario struct {
		failCommand bool
		wantPanic   bool
		panicSubstr string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		runner.Run(getSampleBin(t), "echo", "step1")
		if s.failCommand {
			runner.Run(getSampleBin(t), "exit", "9")
		} else {
			runner.Run(getSampleBin(t), "echo", "step2")
		}

		if s.wantPanic {
			var caught any
			require.Panics(t, func() {
				defer func() {
					if r := recover(); r != nil {
						caught = r
						panic(r)
					}
				}()
				runner.MustWait()
			})
			err, ok := caught.(error)
			require.True(t, ok)
			require.Contains(t, err.Error(), s.panicSubstr)
			return
		}

		results := runner.MustWait()
		require.Len(t, results, 2)
		require.Equal(t, execpool.StatusCompleted, results[0].Status)
		require.Equal(t, execpool.StatusCompleted, results[1].Status)
	}

	t.Run("MustWait succeeds when all commands succeed", func(t *testing.T) {
		check(t, testScenario{failCommand: false, wantPanic: false})
	})

	t.Run("MustWait panics when any command fails", func(t *testing.T) {
		check(t, testScenario{failCommand: true, wantPanic: true, panicSubstr: "exited with code 9"})
	})
}

func TestUnitExecllel_RunnerLifecycle(t *testing.T) {
	type testScenario struct {
		action string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		require.NotNil(t, runner.Pool())

		j := runner.Run(getSampleBin(t), "sleep", "10s")
		time.Sleep(50 * time.Millisecond)

		switch s.action {
		case "stop":
			require.NoError(t, runner.Stop())
			_ = j.Wait()
			require.Equal(t, execpool.StatusStopped, j.Status())
		case "kill":
			require.NoError(t, runner.Kill())
			_ = j.Wait()
			require.Equal(t, execpool.StatusKilled, j.Status())
		}
	}

	t.Run("Stop terminates all active jobs in runner", func(t *testing.T) {
		check(t, testScenario{action: "stop"})
	})

	t.Run("Kill forcefully terminates all active jobs in runner", func(t *testing.T) {
		check(t, testScenario{action: "kill"})
	})
}

func TestUnitExecllel_BatchHelpers(t *testing.T) {
	type testScenario struct {
		failOne bool
		wantErr bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		j1 := runner.Run(getSampleBin(t), "echo", "one")
		cmd2 := []string{"echo", "two"}
		if s.failOne {
			cmd2 = []string{"exit", "1"}
		}
		j2 := runner.Run(getSampleBin(t), cmd2...)

		err := execllel.WaitAll(j1, j2)
		if s.wantErr {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}
	}

	t.Run("WaitAll succeeds on all jobs passing", func(t *testing.T) {
		check(t, testScenario{failOne: false, wantErr: false})
	})

	t.Run("WaitAll fails when one job fails", func(t *testing.T) {
		check(t, testScenario{failOne: true, wantErr: true})
	})
}

func TestUnitExecllel_MustBatchHelpers(t *testing.T) {
	type testScenario struct {
		failOne   bool
		wantPanic bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		j1 := runner.Run(getSampleBin(t), "echo", "one")
		cmd2 := []string{"echo", "two"}
		if s.failOne {
			cmd2 = []string{"exit", "1"}
		}
		j2 := runner.Run(getSampleBin(t), cmd2...)

		if s.wantPanic {
			require.Panics(t, func() {
				_ = execllel.MustWaitAll(j1, j2)
			})
			return
		}

		results := execllel.MustWaitAll(j1, j2)
		require.Len(t, results, 2)
	}

	t.Run("MustWaitAll succeeds when all jobs pass", func(t *testing.T) {
		check(t, testScenario{failOne: false, wantPanic: false})
	})

	t.Run("MustWaitAll panics when a job fails", func(t *testing.T) {
		check(t, testScenario{failOne: true, wantPanic: true})
	})

	t.Run("MustStopAll and MustKillAll terminate jobs without panic", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		j1 := runner.Run(getSampleBin(t), "sleep", "10s")
		j2 := runner.Run(getSampleBin(t), "sleep", "10s")
		time.Sleep(50 * time.Millisecond)

		require.NotPanics(t, func() {
			execllel.MustStopAll(j1)
			execllel.MustKillAll(j2)
		})
		_ = execllel.WaitAll(j1, j2)
		require.Equal(t, execpool.StatusStopped, j1.Status())
		require.Equal(t, execpool.StatusKilled, j2.Status())
	})
}

func TestUnitExecllel_Defaults(t *testing.T) {
	type testScenario struct {
		opts       execllel.Options
		cmd        execpool.Command
		wantStdout string
		wantStderr string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		runner := execllel.New(t.Context(), s.opts)
		defer func() { _ = runner.Close() }()

		job := runner.Push(s.cmd)
		require.NoError(t, job.Wait())
	}

	t.Run("Default Stdout and Stderr are used when command streams are nil", func(t *testing.T) {
		var outBuf bytes.Buffer
		var errBuf bytes.Buffer

		check(t, testScenario{
			opts: execllel.Options{
				Stdout: &outBuf,
				Stderr: &errBuf,
			},
			cmd: execpool.Command{
				Cmd: sampleCmd(t, "stream", "--stdout", "stream-out", "--stderr", "stream-err"),
			},
		})

		require.Contains(t, outBuf.String(), "stream-out")
		require.Contains(t, errBuf.String(), "stream-err")
	})

	t.Run("Default Env is inherited by commands", func(t *testing.T) {
		var outBuf bytes.Buffer

		check(t, testScenario{
			opts: execllel.Options{
				Stdout: &outBuf,
				Env:    []string{"RUNNER_TEST_VAR=injected-val"},
			},
			cmd: execpool.Command{
				Cmd: sampleCmd(t, "env", "RUNNER_TEST_VAR"),
			},
		})

		require.Contains(t, outBuf.String(), "injected-val")
	})

	t.Run("Default Dir is applied when command Dir is empty", func(t *testing.T) {
		tmpDir := t.TempDir()
		var outBuf bytes.Buffer

		check(t, testScenario{
			opts: execllel.Options{
				Stdout: &outBuf,
				Dir:    tmpDir,
			},
			cmd: execpool.Command{
				Cmd: []string{"pwd"},
			},
		})

		resolvedTmp, err := filepath.EvalSymlinks(tmpDir)
		require.NoError(t, err)
		resolvedOut, err := filepath.EvalSymlinks(strings.TrimSpace(outBuf.String()))
		require.NoError(t, err)
		require.Equal(t, resolvedTmp, resolvedOut)
	})

	t.Run("PrefixedOutput defaults to Stderr when Output is nil", func(t *testing.T) {
		var errBuf bytes.Buffer

		check(t, testScenario{
			opts: execllel.Options{
				PrefixedOutput: true,
				Stderr:         &errBuf,
			},
			cmd: execpool.Command{
				ID:  "my-job",
				Cmd: sampleCmd(t, "echo", "prefixed-to-stderr"),
			},
		})

		require.Contains(t, errBuf.String(), "my-job 1 - prefixed-to-stderr")
	})
}

func TestUnitExecllel_ErrutilHelpers(t *testing.T) {
	type testScenario struct {
		name      string
		fn        func()
		wantPanic bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		if s.wantPanic {
			require.Panics(t, s.fn)
		} else {
			require.NotPanics(t, s.fn)
		}
	}

	t.Run("Check does not panic on nil error", func(t *testing.T) {
		check(t, testScenario{
			fn:        func() { execllel.Check(nil) },
			wantPanic: false,
		})
	})

	t.Run("Check panics on non-nil error", func(t *testing.T) {
		check(t, testScenario{
			fn:        func() { execllel.Check(fmt.Errorf("fatal")) },
			wantPanic: true,
		})
	})

	t.Run("Checkf panics with format", func(t *testing.T) {
		check(t, testScenario{
			fn:        func() { execllel.Checkf(fmt.Errorf("base"), "context %s", "details") },
			wantPanic: true,
		})
	})

	t.Run("Must returns value on nil error", func(t *testing.T) {
		val := execllel.Must("hello", nil)
		require.Equal(t, "hello", val)
	})

	t.Run("Must2 returns values on nil error", func(t *testing.T) {
		v1, v2 := execllel.Must2("one", 2, nil)
		require.Equal(t, "one", v1)
		require.Equal(t, 2, v2)
	})
}

func TestUnitRunner_CmdParsing(t *testing.T) {
	type testScenario struct {
		args    []string
		wantID  string
		wantEnv []string
		wantCmd []string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		cmd := execllel.Cmd(s.args[0], s.args[1:]...)
		require.Equal(t, s.wantID, cmd.ID)
		require.Equal(t, s.wantEnv, cmd.Env)
		require.Equal(t, s.wantCmd, cmd.Cmd)

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := runner.Cmd(s.args[0], s.args[1:]...)
		res := job.MustWait()
		require.Equal(t, execpool.StatusCompleted, res.Status)
		if s.wantID != "" {
			require.Equal(t, s.wantID, job.ID())
		}
	}

	t.Run("Parses id prefix and executes", func(t *testing.T) {
		check(t, testScenario{
			args:    []string{"id:my-clean", getSampleBin(t), "echo", "cleaned"},
			wantID:  "my-clean",
			wantEnv: nil,
			wantCmd: []string{getSampleBin(t), "echo", "cleaned"},
		})
	})

	t.Run("Parses leading env vars and executes", func(t *testing.T) {
		check(t, testScenario{
			args:    []string{"TEST_ENV=val1", getSampleBin(t), "env", "TEST_ENV"},
			wantID:  "",
			wantEnv: []string{"TEST_ENV=val1"},
			wantCmd: []string{getSampleBin(t), "env", "TEST_ENV"},
		})
	})

	t.Run("Parses id prefix and leading env vars together", func(t *testing.T) {
		check(t, testScenario{
			args:    []string{"id:build-task", "GOOS=linux", "GOARCH=amd64", getSampleBin(t), "echo", "done"},
			wantID:  "build-task",
			wantEnv: []string{"GOOS=linux", "GOARCH=amd64"},
			wantCmd: []string{getSampleBin(t), "echo", "done"},
		})
	})
}

func TestUnitRunner_MaxConcurrencyDefaults(t *testing.T) {
	type testScenario struct {
		inputConcurrency int
		wantConcurrency  int
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		runner := execllel.New(t.Context(), execllel.Options{
			MaxConcurrency: s.inputConcurrency,
		})
		defer func() { _ = runner.Close() }()

		require.Equal(t, s.wantConcurrency, runner.MaxConcurrency())
	}

	t.Run("Default 0 concurrency adopts host GOMAXPROCS", func(t *testing.T) {
		check(t, testScenario{
			inputConcurrency: 0,
			wantConcurrency:  runtime.GOMAXPROCS(0),
		})
	})

	t.Run("Explicit positive concurrency is preserved", func(t *testing.T) {
		check(t, testScenario{
			inputConcurrency: 3,
			wantConcurrency:  3,
		})
	})

	t.Run("Negative concurrency indicates unlimited", func(t *testing.T) {
		check(t, testScenario{
			inputConcurrency: -1,
			wantConcurrency:  -1,
		})
	})
}

func TestUnitRunner_CommandBuilder(t *testing.T) {
	t.Run("Command builder with WithDir and WithEnv executed via Push", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		tmpDir := t.TempDir()
		cmd := runner.Command("id:builder-test", "FOO=bar", "go", "version").
			WithDir(tmpDir).
			WithEnv("EXTRA=env")

		require.Equal(t, "builder-test", cmd.ID)
		require.Equal(t, tmpDir, cmd.Dir)
		require.Contains(t, cmd.Env, "FOO=bar")
		require.Contains(t, cmd.Env, "EXTRA=env")

		job := runner.Push(cmd)
		require.NoError(t, job.Wait())
	})
}




