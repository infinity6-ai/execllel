package execpool_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/infinity6-ai/execllel/procpool"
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

func TestUnitExecllel_PushAndFutureWait(t *testing.T) {
	type testScenario struct {
		name       string
		commands   []execpool.Command
		wantOutput string
		wantExit   int
		wantErr    bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var outBuf bytes.Buffer
		pool := execpool.New(t.Context(), execpool.Options{
			BeforeProcess: func(c *execpool.Command) error {
				c.Stdout = &outBuf
				return nil
			},
		})
		defer func() { _ = pool.Close() }()

		var lastJob *execpool.Job
		for _, cmd := range s.commands {
			lastJob = pool.Push(cmd)
		}

		err := lastJob.Wait()
		if s.wantErr {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}

		res, resErr := lastJob.Result()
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

	t.Run("Successful single command execution", func(t *testing.T) {
		check(t, testScenario{
			commands: []execpool.Command{
				{ID: "test-echo", Cmd: sampleCmd(t, "echo", "execllel-rocks")},
			},
			wantOutput: "execllel-rocks",
			wantExit:   0,
		})
	})

	t.Run("Command exiting with non-zero returns error and code", func(t *testing.T) {
		check(t, testScenario{
			commands: []execpool.Command{
				{ID: "test-fail", Cmd: sampleCmd(t, "exit", "42")},
			},
			wantExit: 42,
			wantErr:  true,
		})
	})
}

func TestUnitExecllel_DeveloperFlowControl(t *testing.T) {
	type testScenario struct {
		step1Output string
		step2Output string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		var outBuf1 bytes.Buffer
		j1 := pool.Push(execpool.Command{
			ID:     "step1",
			Cmd:    sampleCmd(t, "echo", s.step1Output),
			Stdout: &outBuf1,
		})
		require.NoError(t, j1.Wait())
		out1 := strings.TrimSpace(outBuf1.String())
		require.Equal(t, s.step1Output, out1)

		var outBuf2 bytes.Buffer
		j2 := pool.Push(execpool.Command{
			ID:     "step2",
			Cmd:    sampleCmd(t, "echo", out1+"-"+s.step2Output),
			Stdout: &outBuf2,
		})
		require.NoError(t, j2.Wait())
		out2 := strings.TrimSpace(outBuf2.String())
		require.Equal(t, s.step1Output+"-"+s.step2Output, out2)
	}

	t.Run("Developer controls sequential execution order", func(t *testing.T) {
		check(t, testScenario{
			step1Output: "hello",
			step2Output: "world",
		})
	})
}

func TestUnitExecllel_BatchWaitAll(t *testing.T) {
	type testScenario struct {
		failSecond bool
		wantErr    bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		cmd2 := sampleCmd(t, "echo", "second")
		if s.failSecond {
			cmd2 = sampleCmd(t, "exit", "1")
		}

		j1 := pool.Push(execpool.Command{ID: "j1", Cmd: sampleCmd(t, "echo", "first")})
		j2 := pool.Push(execpool.Command{ID: "j2", Cmd: cmd2})
		j3 := pool.Push(execpool.Command{ID: "j3", Cmd: sampleCmd(t, "echo", "third")})

		err := execpool.WaitAll(j1, j2, j3)
		if s.wantErr {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
			require.Equal(t, execpool.StatusCompleted, j1.Status())
			require.Equal(t, execpool.StatusCompleted, j2.Status())
			require.Equal(t, execpool.StatusCompleted, j3.Status())
		}
	}

	t.Run("WaitAll succeeds when all jobs succeed", func(t *testing.T) {
		check(t, testScenario{failSecond: false, wantErr: false})
	})

	t.Run("WaitAll returns error when any job fails", func(t *testing.T) {
		check(t, testScenario{failSecond: true, wantErr: true})
	})
}

func TestUnitExecllel_BatchStopAllAndKillAll(t *testing.T) {
	type testScenario struct {
		useKill bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		j1 := pool.Push(execpool.Command{ID: "sleep1", Cmd: sampleCmd(t, "sleep", "10s")})
		j2 := pool.Push(execpool.Command{ID: "sleep2", Cmd: sampleCmd(t, "sleep", "10s")})

		time.Sleep(50 * time.Millisecond)

		if s.useKill {
			require.NoError(t, execpool.KillAll(j1, j2))
			require.Error(t, execpool.WaitAll(j1, j2))
			require.Equal(t, execpool.StatusKilled, j1.Status())
			require.Equal(t, execpool.StatusKilled, j2.Status())
		} else {
			require.NoError(t, execpool.StopAll(j1, j2))
			require.Error(t, execpool.WaitAll(j1, j2))
			require.Equal(t, execpool.StatusStopped, j1.Status())
			require.Equal(t, execpool.StatusStopped, j2.Status())
		}
	}

	t.Run("StopAll gracefully terminates batch of jobs", func(t *testing.T) {
		check(t, testScenario{useKill: false})
	})

	t.Run("KillAll forcefully terminates batch of jobs", func(t *testing.T) {
		check(t, testScenario{useKill: true})
	})
}

func TestUnitExecpool_MustBatchHelpers(t *testing.T) {
	type testScenario struct {
		failSecond bool
		wantPanic  bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		cmd2 := sampleCmd(t, "echo", "two")
		if s.failSecond {
			cmd2 = sampleCmd(t, "exit", "4")
		}

		j1 := pool.Push(execpool.Command{ID: "j1", Cmd: sampleCmd(t, "echo", "one")})
		j2 := pool.Push(execpool.Command{ID: "j2", Cmd: cmd2})

		if s.wantPanic {
			require.Panics(t, func() {
				_ = execpool.MustWaitAll(j1, j2)
			})
			return
		}

		results := execpool.MustWaitAll(j1, j2)
		require.Len(t, results, 2)
		require.Equal(t, execpool.StatusCompleted, results[0].Status)
		require.Equal(t, execpool.StatusCompleted, results[1].Status)
	}

	t.Run("MustWaitAll succeeds when all jobs complete successfully", func(t *testing.T) {
		check(t, testScenario{failSecond: false, wantPanic: false})
	})

	t.Run("MustWaitAll panics when any job fails", func(t *testing.T) {
		check(t, testScenario{failSecond: true, wantPanic: true})
	})

	t.Run("MustStopAll and MustKillAll terminate jobs without panic", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		j1 := pool.Push(execpool.Command{ID: "s1", Cmd: sampleCmd(t, "sleep", "10s")})
		j2 := pool.Push(execpool.Command{ID: "s2", Cmd: sampleCmd(t, "sleep", "10s")})
		time.Sleep(50 * time.Millisecond)

		require.NotPanics(t, func() {
			execpool.MustStopAll(j1)
			execpool.MustKillAll(j2)
		})
		require.Error(t, execpool.WaitAll(j1, j2))
		require.Equal(t, execpool.StatusStopped, j1.Status())
		require.Equal(t, execpool.StatusKilled, j2.Status())
	})
}


func TestUnitExecllel_BeforeProcess(t *testing.T) {
	type testScenario struct {
		envKey string
		envVal string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var streamBuf bytes.Buffer

		pool := execpool.New(t.Context(), execpool.Options{
			BeforeProcess: func(cmd *execpool.Command) error {
				cmd.Env = append(cmd.Env, s.envKey+"="+s.envVal)
				cmd.Stdout = &streamBuf
				return nil
			},
		})
		defer func() { _ = pool.Close() }()

		job := pool.Push(execpool.Command{
			ID:  "hook-test",
			Cmd: sampleCmd(t, "env", s.envKey),
		})

		require.NoError(t, job.Wait())
		res, resErr := job.Result()
		require.NoError(t, resErr)
		require.NotNil(t, res)
		require.Equal(t, execpool.StatusCompleted, res.Status)

		require.Contains(t, streamBuf.String(), s.envVal)
	}

	t.Run("BeforeProcess hook injects environment and streams stdout", func(t *testing.T) {
		check(t, testScenario{
			envKey: "TEST_HOOK_ENV",
			envVal: "hook-works-wonderfully",
		})
	})
}

func TestUnitExecllel_JobStatusString(t *testing.T) {
	type testScenario struct {
		status execpool.JobStatus
		want   string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		require.Equal(t, s.want, string(s.status))
		require.Equal(t, s.want, s.status.String())
	}

	t.Run("StatusPending has correct string value", func(t *testing.T) {
		check(t, testScenario{status: execpool.StatusPending, want: "pending"})
	})

	t.Run("StatusRunning has correct string value", func(t *testing.T) {
		check(t, testScenario{status: execpool.StatusRunning, want: "running"})
	})

	t.Run("StatusCompleted has correct string value", func(t *testing.T) {
		check(t, testScenario{status: execpool.StatusCompleted, want: "completed"})
	})

	t.Run("StatusFailed has correct string value", func(t *testing.T) {
		check(t, testScenario{status: execpool.StatusFailed, want: "failed"})
	})

	t.Run("StatusStopped has correct string value", func(t *testing.T) {
		check(t, testScenario{status: execpool.StatusStopped, want: "stopped"})
	})

	t.Run("StatusKilled has correct string value", func(t *testing.T) {
		check(t, testScenario{status: execpool.StatusKilled, want: "killed"})
	})
}

func TestUnitExecllel_JobStopAndKill(t *testing.T) {
	type testScenario struct {
		useKill bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		job := pool.Push(execpool.Command{
			ID:  "sleep-job",
			Cmd: sampleCmd(t, "sleep", "10s"),
		})

		time.Sleep(50 * time.Millisecond)
		require.Equal(t, execpool.StatusRunning, job.Status())

		var err error
		if s.useKill {
			err = job.Kill()
		} else {
			err = job.Stop()
		}
		require.NoError(t, err)

		require.Error(t, job.Wait())
		if s.useKill {
			require.Equal(t, execpool.StatusKilled, job.Status())
		} else {
			require.Equal(t, execpool.StatusStopped, job.Status())
		}
	}

	t.Run("Stop gracefully terminates long running process", func(t *testing.T) {
		check(t, testScenario{useKill: false})
	})

	t.Run("Kill forcefully terminates long running process", func(t *testing.T) {
		check(t, testScenario{useKill: true})
	})
}

func TestUnitExecllel_ManagerStopKillClose(t *testing.T) {
	type testScenario struct {
		action string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		procpool.ResetDefault()
		t.Setenv(procpool.EnvMaxProcs, "")
		pool := execpool.New(t.Context(), execpool.Options{})

		j1 := pool.Push(execpool.Command{
			ID:  "sleep-1",
			Cmd: sampleCmd(t, "sleep", "10s"),
		})
		j2 := pool.Push(execpool.Command{
			ID:  "sleep-2",
			Cmd: sampleCmd(t, "sleep", "10s"),
		})

		time.Sleep(50 * time.Millisecond)

		switch s.action {
		case "stop":
			require.NoError(t, pool.Stop())
			_ = pool.Wait()
			require.Equal(t, execpool.StatusStopped, j1.Status())
			require.Equal(t, execpool.StatusStopped, j2.Status())
		case "kill":
			require.NoError(t, pool.Kill())
			_ = pool.Wait()
			require.Equal(t, execpool.StatusKilled, j1.Status())
			require.Equal(t, execpool.StatusKilled, j2.Status())
		case "close":
			require.NoError(t, pool.Close())
			require.Equal(t, execpool.StatusKilled, j1.Status())
			require.Equal(t, execpool.StatusKilled, j2.Status())
		}
	}

	t.Run("Stop terminates all active jobs", func(t *testing.T) {
		check(t, testScenario{action: "stop"})
	})

	t.Run("Kill terminates all active jobs immediately", func(t *testing.T) {
		check(t, testScenario{action: "kill"})
	})

	t.Run("Close kills and waits for all jobs", func(t *testing.T) {
		check(t, testScenario{action: "close"})
	})
}

func TestUnitExecllel_CommandResultJSON(t *testing.T) {
	type testScenario struct {
		result   execpool.CommandResult
		contains []string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		data, err := json.Marshal(s.result)
		require.NoError(t, err)
		str := string(data)
		for _, substr := range s.contains {
			require.Contains(t, str, substr)
		}
	}

	t.Run("Serializes with snake_case keys", func(t *testing.T) {
		exitCode := 0
		now := time.Now()
		check(t, testScenario{
			result: execpool.CommandResult{
				Command: &execpool.Command{
					ID:  "cmd-1",
					Cmd: sampleCmd(t, "echo", "ok"),
				},
				Status:     execpool.StatusCompleted,
				ExitCode:   &exitCode,
				ErrMessage: "simulated error",
				StartTime:  &now,
				EndTime:    &now,
			},
			contains: []string{
				`"command":`,
				`"id":"cmd-1"`,
				`"status":"completed"`,
				`"exit_code":0`,
				`"err_message":"simulated error"`,
				`"start_time":`,
				`"end_time":`,
			},
		})
	})
}

func TestUnitExecllel_ResultAnytime(t *testing.T) {
	type testScenario struct {
		cmd execpool.Command
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		job := pool.Push(s.cmd)

		// 1. Result() is immediately safe to call before/during execution
		initialRes, initialErr := job.Result()
		require.NoError(t, initialErr)
		require.NotNil(t, initialRes)
		require.NotNil(t, initialRes.Command)
		require.Equal(t, s.cmd.ID, initialRes.Command.ID)

		// 2. Wait for completion
		require.NoError(t, job.Wait())

		// 3. Result() after completion contains terminal metadata
		finalRes, finalErr := job.Result()
		require.NoError(t, finalErr)
		require.NotNil(t, finalRes)
		require.Equal(t, execpool.StatusCompleted, finalRes.Status)
		require.NotNil(t, finalRes.ExitCode)
		require.Equal(t, 0, *finalRes.ExitCode)
		require.NotNil(t, finalRes.StartTime)
		require.NotNil(t, finalRes.EndTime)
		require.True(t, finalRes.EndTime.Sub(*finalRes.StartTime) >= 0)
	}

	t.Run("Result is valid and safe at any point in lifecycle", func(t *testing.T) {
		check(t, testScenario{
			cmd: execpool.Command{
				ID:  "test-anytime",
				Cmd: sampleCmd(t, "echo", "anytime"),
			},
		})
	})
}

func TestUnitExecllel_AfterProcess(t *testing.T) {
	type testScenario struct {
		cmd        execpool.Command
		wantStatus execpool.JobStatus
		wantExit   int
		wantErr    bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		var (
			mu           sync.Mutex
			called       bool
			capturedCmd  *execpool.Command
			capturedRes  *execpool.CommandResult
			hookFinished bool
		)

		pool := execpool.New(t.Context(), execpool.Options{
			AfterProcess: func(res *execpool.CommandResult) (bool, error) {
				mu.Lock()
				defer mu.Unlock()
				called = true
				capturedCmd = res.Command
				capturedRes = res
				hookFinished = true
				return false, nil
			},
		})
		defer func() { _ = pool.Close() }()

		job := pool.Push(s.cmd)
		err := job.Wait()
		if s.wantErr {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}

		mu.Lock()
		defer mu.Unlock()
		require.True(t, called, "AfterProcess should have been called")
		require.True(t, hookFinished, "AfterProcess hook should have finished before Wait returned")
		require.NotNil(t, capturedCmd)
		require.NotNil(t, capturedRes)
		require.Equal(t, s.cmd.ID, capturedCmd.ID)
		require.Equal(t, s.wantStatus, capturedRes.Status)
		if capturedRes.ExitCode != nil {
			require.Equal(t, s.wantExit, *capturedRes.ExitCode)
		}
	}

	t.Run("Invokes AfterProcess on successful command completion", func(t *testing.T) {
		check(t, testScenario{
			cmd: execpool.Command{
				ID:  "after-success",
				Cmd: sampleCmd(t, "echo", "success-hook"),
			},
			wantStatus: execpool.StatusCompleted,
			wantExit:   0,
			wantErr:    false,
		})
	})

	t.Run("Invokes AfterProcess on non-zero exit code failure", func(t *testing.T) {
		check(t, testScenario{
			cmd: execpool.Command{
				ID:  "after-fail",
				Cmd: sampleCmd(t, "exit", "7"),
			},
			wantStatus: execpool.StatusFailed,
			wantExit:   7,
			wantErr:    true,
		})
	})

	t.Run("Invokes AfterProcess on empty command validation failure", func(t *testing.T) {
		check(t, testScenario{
			cmd: execpool.Command{
				ID:  "after-empty",
				Cmd: []string{},
			},
			wantStatus: execpool.StatusFailed,
			wantErr:    true,
		})
	})

	t.Run("Invokes AfterProcess on binary start failure", func(t *testing.T) {
		check(t, testScenario{
			cmd: execpool.Command{
				ID:  "after-start-fail",
				Cmd: []string{"/nonexistent/binary/path/that/cannot/exist"},
			},
			wantStatus: execpool.StatusFailed,
			wantExit:   -1,
			wantErr:    true,
		})
	})
}

func TestUnitExecllel_ProcessLifecycleHooksOrder(t *testing.T) {
	type testScenario struct {
		cmd execpool.Command
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		var (
			mu     sync.Mutex
			events []string
			outBuf bytes.Buffer
		)

		pool := execpool.New(t.Context(), execpool.Options{
			BeforeProcess: func(c *execpool.Command) error {
				mu.Lock()
				defer mu.Unlock()
				events = append(events, "before:"+c.ID)
				c.Stdout = &outBuf
				return nil
			},
			AfterProcess: func(res *execpool.CommandResult) (bool, error) {
				mu.Lock()
				defer mu.Unlock()
				events = append(events, "after:"+res.Command.ID)
				return false, nil
			},
		})
		defer func() { _ = pool.Close() }()

		job := pool.Push(s.cmd)
		require.NoError(t, job.Wait())

		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, []string{"before:" + s.cmd.ID, "after:" + s.cmd.ID}, events)
		require.Contains(t, outBuf.String(), "lifecycle-test")
	}

	t.Run("Lifecycle hooks are called in order around process execution", func(t *testing.T) {
		check(t, testScenario{
			cmd: execpool.Command{
				ID:  "lifecycle-1",
				Cmd: sampleCmd(t, "echo", "lifecycle-test"),
			},
		})
	})
}

func TestUnitExecllel_BeforeProcessError(t *testing.T) {
	type testScenario struct {
		hookErr     error
		ignoreError bool
		wantPoolErr bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		var (
			mu          sync.Mutex
			afterCalled bool
			afterStatus execpool.JobStatus
		)

		pool := execpool.New(t.Context(), execpool.Options{
			BeforeProcess: func(cmd *execpool.Command) error {
				return s.hookErr
			},
			AfterProcess: func(res *execpool.CommandResult) (bool, error) {
				mu.Lock()
				defer mu.Unlock()
				afterCalled = true
				afterStatus = res.Status
				return s.ignoreError, nil
			},
		})
		defer func() { _ = pool.Close() }()

		job := pool.Push(execpool.Command{
			ID:  "before-err-test",
			Cmd: sampleCmd(t, "echo", "should-not-run"),
		})

		waitErr := job.Wait()
		require.Error(t, waitErr)
		require.Contains(t, waitErr.Error(), "before process hook failed")
		require.Contains(t, waitErr.Error(), s.hookErr.Error())

		res, resErr := job.Result()
		require.Error(t, resErr)
		require.NotNil(t, res)
		require.Equal(t, execpool.StatusFailed, res.Status)
		require.Nil(t, res.ExitCode, "process should not have been executed")

		poolErr := pool.Wait()
		if s.wantPoolErr {
			require.Error(t, poolErr)
		} else {
			require.NoError(t, poolErr)
		}

		mu.Lock()
		defer mu.Unlock()
		require.True(t, afterCalled, "AfterProcess should be called after BeforeProcess fails")
		require.Equal(t, execpool.StatusFailed, afterStatus)
	}

	t.Run("BeforeProcess error aborts execution and marks job as failed", func(t *testing.T) {
		check(t, testScenario{
			hookErr:     fmt.Errorf("simulated setup failure"),
			ignoreError: false,
			wantPoolErr: true,
		})
	})

	t.Run("BeforeProcess error with IgnoreError does not fail pool", func(t *testing.T) {
		check(t, testScenario{
			hookErr:     fmt.Errorf("ignorable setup failure"),
			ignoreError: true,
			wantPoolErr: false,
		})
	})
}

func TestUnitExecllel_AfterProcessError(t *testing.T) {
	type testScenario struct {
		hookErr     error
		ignoreError bool
		wantPoolErr bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		pool := execpool.New(t.Context(), execpool.Options{
			AfterProcess: func(res *execpool.CommandResult) (bool, error) {
				return s.ignoreError, s.hookErr
			},
		})
		defer func() { _ = pool.Close() }()

		job := pool.Push(execpool.Command{
			ID:  "after-err-test",
			Cmd: sampleCmd(t, "echo", "executed-ok"),
		})

		waitErr := job.Wait()
		require.Error(t, waitErr)
		require.Contains(t, waitErr.Error(), "after process hook failed")
		require.Contains(t, waitErr.Error(), s.hookErr.Error())

		res, resErr := job.Result()
		require.Error(t, resErr)
		require.NotNil(t, res)
		require.Equal(t, execpool.StatusFailed, res.Status)
		require.NotNil(t, res.ExitCode)
		require.Equal(t, 0, *res.ExitCode, "original process exited successfully")

		poolErr := pool.Wait()
		if s.wantPoolErr {
			require.Error(t, poolErr)
		} else {
			require.NoError(t, poolErr)
		}
	}

	t.Run("AfterProcess error overrides successful command to failed", func(t *testing.T) {
		check(t, testScenario{
			hookErr:     fmt.Errorf("simulated cleanup failure"),
			ignoreError: false,
			wantPoolErr: true,
		})
	})

	t.Run("AfterProcess error with ignoreOriginalErr=true still fails pool with hook error", func(t *testing.T) {
		check(t, testScenario{
			hookErr:     fmt.Errorf("cleanup failure"),
			ignoreError: true,
			wantPoolErr: true,
		})
	})
}

func TestUnitExecllel_AfterProcessIgnoreAndJoinError(t *testing.T) {
	t.Run("AfterProcess returns ignoreError=true to suppress command failure in pool", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{
			AfterProcess: func(res *execpool.CommandResult) (bool, error) {
				if res.ExitCode != nil && *res.ExitCode == 7 {
					return true, nil
				}
				return false, nil
			},
		})
		defer func() { _ = pool.Close() }()

		job := pool.Push(execpool.Command{
			ID:  "exit-7",
			Cmd: sampleCmd(t, "exit", "7"),
		})

		require.Error(t, job.Wait())
		require.NoError(t, pool.Wait())
	})

	t.Run("AfterProcess returns ignoreOriginalErr=true with new error replaces original error and fails pool", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{
			AfterProcess: func(res *execpool.CommandResult) (bool, error) {
				return true, fmt.Errorf("custom replacement error")
			},
		})
		defer func() { _ = pool.Close() }()

		job := pool.Push(execpool.Command{
			ID:  "exit-replace",
			Cmd: sampleCmd(t, "exit", "3"),
		})

		waitErr := job.Wait()
		require.Error(t, waitErr)
		require.Contains(t, waitErr.Error(), "custom replacement error")
		require.NotContains(t, waitErr.Error(), "exited with code 3")

		poolErr := pool.Wait()
		require.Error(t, poolErr)
		require.Contains(t, poolErr.Error(), "custom replacement error")
		require.NotContains(t, poolErr.Error(), "exited with code 3")
	})

	t.Run("AfterProcess returns ignoreError=false with error joining process and hook errors", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{
			AfterProcess: func(res *execpool.CommandResult) (bool, error) {
				return false, fmt.Errorf("cleanup failed")
			},
		})
		defer func() { _ = pool.Close() }()

		job := pool.Push(execpool.Command{
			ID:  "exit-join",
			Cmd: sampleCmd(t, "exit", "5"),
		})

		waitErr := job.Wait()
		require.Error(t, waitErr)
		require.Contains(t, waitErr.Error(), "exited with code 5")
		require.Contains(t, waitErr.Error(), "cleanup failed")

		poolErr := pool.Wait()
		require.Error(t, poolErr)
		require.Contains(t, poolErr.Error(), "exited with code 5")
		require.Contains(t, poolErr.Error(), "cleanup failed")
	})
}

func TestUnitExecllel_CommandTimeoutProcessGroup(t *testing.T) {
	t.Run("Command timeout terminates process group promptly", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		start := time.Now()
		job := pool.Push(execpool.Command{
			ID:      "timeout-test",
			Cmd:     sampleCmd(t, "sleep", "10s"),
			Timeout: 200 * time.Millisecond,
		})

		waitErr := job.Wait()
		elapsed := time.Since(start)

		require.Error(t, waitErr)
		require.Less(t, elapsed, 3*time.Second, "process group should be terminated by timeout promptly")

		res, resErr := job.Result()
		require.Error(t, resErr)
		require.NotNil(t, res)
		require.Equal(t, execpool.StatusFailed, res.Status)
	})
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestUnitExecllel_JobSignal(t *testing.T) {
	t.Run("Signal forwards OS signal to running command", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		var outBuf syncBuffer
		job := pool.Push(execpool.Command{
			ID:     "trap-job",
			Cmd:    sampleCmd(t, "trap"),
			Stdout: &outBuf,
		})

		require.Eventually(t, func() bool {
			return strings.Contains(outBuf.String(), "ready")
		}, 2*time.Second, 20*time.Millisecond)

		require.NoError(t, job.Signal(os.Interrupt))

		require.NoError(t, job.Wait())
		require.Contains(t, outBuf.String(), "caught signal: interrupt")
	})
}

func TestUnitExecllel_CancelPendingJobConcurrentlyStopped(t *testing.T) {
	t.Run("Does not leak WaitGroup when pending job is stopped before context cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		pool := execpool.New(ctx, execpool.Options{
			ProcPool: procpool.New(1),
		})

		// Job 1 occupies the single concurrency slot
		job1 := pool.Push(execpool.Command{
			ID:  "occupier",
			Cmd: sampleCmd(t, "sleep", "1s"),
		})

		// Job 2 is queued and waiting for concurrency slot
		job2 := pool.Push(execpool.Command{
			ID:  "waiting-job",
			Cmd: sampleCmd(t, "echo", "never"),
		})

		// Stop job2 while it is pending
		require.NoError(t, job2.Stop())
		require.Equal(t, execpool.StatusStopped, job2.Status())

		// Cancel context while job2's runJob is waiting for concurrency slot
		cancel()

		// Stop job1 so pool can exit
		require.NoError(t, job1.Stop())

		// Wait must unblock cleanly and not deadlock/hang
		done := make(chan struct{})
		go func() {
			_ = pool.Wait()
			close(done)
		}()

		select {
		case <-done:
			// Passed!
		case <-time.After(2 * time.Second):
			t.Fatal("pool.Wait() deadlocked due to leaked WaitGroup in cancelPendingJob")
		}
	})
}

func TestUnitExecllel_CmdMethod(t *testing.T) {
	type testScenario struct {
		input       []string
		wantID      string
		wantName    string
		wantCmd     []string
		wantEnv     []string
		wantSuccess bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var cmd execpool.Command
		if len(s.input) > 0 {
			cmd = execpool.Cmd(s.input[0], s.input[1:]...)
		} else {
			cmd = execpool.Cmd("")
		}
		require.Equal(t, s.wantID, cmd.ID)
		require.Equal(t, s.wantName, cmd.Name)
		require.Equal(t, s.wantCmd, cmd.Cmd)
		require.Equal(t, s.wantEnv, cmd.Env)

		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		var job *execpool.Job
		if len(s.input) > 0 {
			job = pool.Cmd(s.input[0], s.input[1:]...)
		} else {
			job = pool.Cmd("")
		}
		err := job.Wait()
		if s.wantSuccess {
			require.NoError(t, err)
			require.Equal(t, execpool.StatusCompleted, job.Status())
			if s.wantID != "" {
				require.Equal(t, s.wantID, job.ID())
			}
		} else {
			require.Error(t, err)
			require.Equal(t, execpool.StatusFailed, job.Status())
		}
	}

	t.Run("Command with executable and arguments", func(t *testing.T) {
		check(t, testScenario{
			input:       []string{getSampleBin(t), "echo", "pushcmd-works"},
			wantID:      "",
			wantName:    getSampleBin(t),
			wantCmd:     []string{getSampleBin(t), "echo", "pushcmd-works"},
			wantEnv:     nil,
			wantSuccess: true,
		})
	})

	t.Run("Command with explicit id prefix", func(t *testing.T) {
		check(t, testScenario{
			input:       []string{"id:custom-clean", getSampleBin(t), "echo", "clean-complete"},
			wantID:      "custom-clean",
			wantName:    getSampleBin(t),
			wantCmd:     []string{getSampleBin(t), "echo", "clean-complete"},
			wantEnv:     nil,
			wantSuccess: true,
		})
	})

	t.Run("Command with leading environment variables", func(t *testing.T) {
		check(t, testScenario{
			input:       []string{"FOO=bar", "BAZ=qux", getSampleBin(t), "env", "FOO"},
			wantID:      "",
			wantName:    getSampleBin(t),
			wantCmd:     []string{getSampleBin(t), "env", "FOO"},
			wantEnv:     []string{"FOO=bar", "BAZ=qux"},
			wantSuccess: true,
		})
	})

	t.Run("Command with id prefix and leading environment variables", func(t *testing.T) {
		check(t, testScenario{
			input:       []string{"id:my-env-task", "TEST_KEY=secret_val", getSampleBin(t), "env", "TEST_KEY"},
			wantID:      "my-env-task",
			wantName:    getSampleBin(t),
			wantCmd:     []string{getSampleBin(t), "env", "TEST_KEY"},
			wantEnv:     []string{"TEST_KEY=secret_val"},
			wantSuccess: true,
		})
	})

	t.Run("Arguments with equals after command are not treated as env vars", func(t *testing.T) {
		check(t, testScenario{
			input:       []string{getSampleBin(t), "echo", "flag=value", "tags=prod"},
			wantID:      "",
			wantName:    getSampleBin(t),
			wantCmd:     []string{getSampleBin(t), "echo", "flag=value", "tags=prod"},
			wantEnv:     nil,
			wantSuccess: true,
		})
	})

	t.Run("Empty command fails validation", func(t *testing.T) {
		check(t, testScenario{
			input:       []string{""},
			wantID:      "",
			wantName:    "",
			wantCmd:     nil,
			wantEnv:     nil,
			wantSuccess: false,
		})
	})
}

func TestUnitJob_MustWait(t *testing.T) {
	type testScenario struct {
		cmd         execpool.Command
		wantPanic   bool
		panicSubstr string
		wantStatus  execpool.JobStatus
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		job := pool.Push(s.cmd)

		if s.wantPanic {
			var caught any
			require.Panics(t, func() {
				defer func() {
					if r := recover(); r != nil {
						caught = r
						panic(r)
					}
				}()
				_ = job.MustWait()
			})
			err, ok := caught.(error)
			require.True(t, ok)
			require.Contains(t, err.Error(), s.panicSubstr)
			return
		}

		res := job.MustWait()
		require.NotNil(t, res)
		require.Equal(t, s.wantStatus, res.Status)
	}

	t.Run("Successful job returns result without panic", func(t *testing.T) {
		check(t, testScenario{
			cmd:        execpool.Cmd(getSampleBin(t), "echo", "ok"),
			wantPanic:  false,
			wantStatus: execpool.StatusCompleted,
		})
	})

	t.Run("Failing job panics with error", func(t *testing.T) {
		check(t, testScenario{
			cmd:         execpool.Cmd(getSampleBin(t), "exit", "7"),
			wantPanic:   true,
			panicSubstr: "exited with code 7",
		})
	})
}

func TestUnitExecllel_MustWait(t *testing.T) {
	type testScenario struct {
		commands    []execpool.Command
		wantPanic   bool
		panicSubstr string
		wantCount   int
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		for _, cmd := range s.commands {
			pool.Push(cmd)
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
				_ = pool.MustWait()
			})
			err, ok := caught.(error)
			require.True(t, ok)
			require.Contains(t, err.Error(), s.panicSubstr)
			return
		}

		results := pool.MustWait()
		require.Len(t, results, s.wantCount)
		for _, res := range results {
			require.Equal(t, execpool.StatusCompleted, res.Status)
		}
	}

	t.Run("All successful commands return results", func(t *testing.T) {
		check(t, testScenario{
			commands: []execpool.Command{
				execpool.Cmd(getSampleBin(t), "echo", "first"),
				execpool.Cmd(getSampleBin(t), "echo", "second"),
			},
			wantPanic: false,
			wantCount: 2,
		})
	})

	t.Run("Any failing command causes pool MustWait to panic", func(t *testing.T) {
		check(t, testScenario{
			commands: []execpool.Command{
				execpool.Cmd(getSampleBin(t), "echo", "ok"),
				execpool.Cmd(getSampleBin(t), "exit", "5"),
			},
			wantPanic:   true,
			panicSubstr: "exited with code 5",
		})
	})
}

func TestUnitExecpool_ProcPoolDefaults(t *testing.T) {
	type testScenario struct {
		pool            *procpool.Pool
		wantConcurrency int
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		procpool.ResetDefault()
		t.Setenv(procpool.EnvMaxProcs, "")
		pool := execpool.New(t.Context(), execpool.Options{
			ProcPool: s.pool,
		})
		defer func() { _ = pool.Close() }()

		require.Equal(t, s.wantConcurrency, pool.MaxConcurrency())
	}

	t.Run("Default nil ProcPool adopts host GOMAXPROCS via procpool.Default", func(t *testing.T) {
		check(t, testScenario{
			pool:            nil,
			wantConcurrency: runtime.GOMAXPROCS(0),
		})
	})

	t.Run("Explicit positive ProcPool capacity is preserved", func(t *testing.T) {
		check(t, testScenario{
			pool:            procpool.New(5),
			wantConcurrency: 5,
		})
	})

	t.Run("Negative capacity indicates unlimited", func(t *testing.T) {
		check(t, testScenario{
			pool:            procpool.NewUnlimited(),
			wantConcurrency: -1,
		})
	})

	t.Run("Explicit ProcPool is used directly and returned by ProcPool()", func(t *testing.T) {
		pp := procpool.New(6)
		pool := execpool.New(t.Context(), execpool.Options{
			ProcPool: pp,
		})
		defer func() { _ = pool.Close() }()
		require.Equal(t, pp, pool.ProcPool())
		require.Equal(t, 6, pool.MaxConcurrency())
	})
}

func TestUnitCommand_WithBuilders(t *testing.T) {
	t.Run("Fluent With builders configure all Command properties", func(t *testing.T) {
		var outBuf, errBuf bytes.Buffer
		cmd := execpool.Cmd("echo", "hello").
			WithID("custom-id").
			WithName("custom-name").
			WithDir("/tmp").
			WithEnv("FOO=bar", "BAZ=qux").
			WithTimeout(10 * time.Second).
			WithStdout(&outBuf).
			WithStderr(&errBuf).
			WithArgs("world")

		require.Equal(t, "custom-id", cmd.ID)
		require.Equal(t, "custom-name", cmd.Name)
		require.Equal(t, "/tmp", cmd.Dir)
		require.Equal(t, []string{"FOO=bar", "BAZ=qux"}, cmd.Env)
		require.Equal(t, 10*time.Second, cmd.Timeout)
		require.Equal(t, &outBuf, cmd.Stdout)
		require.Equal(t, &errBuf, cmd.Stderr)
		require.Equal(t, []string{"echo", "hello", "world"}, cmd.Cmd)
	})

	t.Run("WithOutput sets both Stdout and Stderr", func(t *testing.T) {
		var combinedBuf bytes.Buffer
		cmd := execpool.Cmd("ls").WithOutput(&combinedBuf)
		require.Equal(t, &combinedBuf, cmd.Stdout)
		require.Equal(t, &combinedBuf, cmd.Stderr)
	})

	t.Run("WithId sets command ID identically to WithID", func(t *testing.T) {
		cmd := execpool.Cmd("ls").WithId("alias-id")
		require.Equal(t, "alias-id", cmd.ID)
	})

	t.Run("WithIgnoreError sets IgnoreError on Command", func(t *testing.T) {
		cmd1 := execpool.Cmd("ls").WithIgnoreError()
		require.True(t, cmd1.IgnoreError)

		cmd2 := execpool.Cmd("ls").WithIgnoreError(true)
		require.True(t, cmd2.IgnoreError)

		cmd3 := cmd2.WithIgnoreError(false)
		require.False(t, cmd3.IgnoreError)
	})

	t.Run("WithMustFail sets MustFail on Command", func(t *testing.T) {
		cmd1 := execpool.Cmd("ls").WithMustFail()
		require.True(t, cmd1.MustFail)

		cmd2 := execpool.Cmd("ls").WithMustFail(true)
		require.True(t, cmd2.MustFail)

		cmd3 := cmd2.WithMustFail(false)
		require.False(t, cmd3.MustFail)
	})
}

func TestUnitJob_WithMustFail(t *testing.T) {
	t.Run("WithMustFail succeeds when command exits with non-zero code", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		args := sampleCmd(t, "exit", "1")
		job := pool.Cmd(args[0], args[1:]...).WithMustFail()
		require.True(t, job.IsMustFail())

		var res *execpool.CommandResult
		require.NotPanics(t, func() {
			res = job.MustWait()
		})
		require.NotNil(t, res)
		require.Equal(t, execpool.StatusCompleted, res.Status)
		require.NotNil(t, res.ExitCode)
		require.Equal(t, 1, *res.ExitCode)

		// Wait should succeed
		require.NoError(t, job.Wait())

		// pool.Wait should succeed without error
		require.NoError(t, pool.Wait())
	})

	t.Run("WithMustFail fails when command exits with 0", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		args := sampleCmd(t, "echo", "should-fail")
		job := pool.Cmd(args[0], args[1:]...).WithMustFail()

		require.Panics(t, func() {
			job.MustWait()
		})

		err := job.Wait()
		require.Error(t, err)
		require.Contains(t, err.Error(), "was expected to fail, but succeeded with exit code 0")

		res, _ := job.Result()
		require.Equal(t, execpool.StatusFailed, res.Status)
		require.NotNil(t, res.ExitCode)
		require.Equal(t, 0, *res.ExitCode)

		require.Error(t, pool.Wait())
	})

	t.Run("Command WithMustFail propagates to Job through Push", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		args := sampleCmd(t, "exit", "3")
		cmd := execpool.Cmd(args[0], args[1:]...).WithMustFail()
		job := pool.Push(cmd)
		require.True(t, job.IsMustFail())

		require.NoError(t, job.Wait())
		require.NoError(t, pool.Wait())
	})
}

func TestUnitJob_WithIgnoreError(t *testing.T) {
	t.Run("WithIgnoreError suppresses error on failing job and pool", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		args := sampleCmd(t, "exit", "1")
		job := pool.Cmd(args[0], args[1:]...).WithIgnoreError()
		require.True(t, job.IsIgnoreError())

		// MustWait should NOT panic
		var res *execpool.CommandResult
		require.NotPanics(t, func() {
			res = job.MustWait()
		})
		require.NotNil(t, res)
		require.Equal(t, execpool.StatusFailed, res.Status)
		require.NotNil(t, res.ExitCode)
		require.Equal(t, 1, *res.ExitCode)

		// Wait should return nil
		require.NoError(t, job.Wait())

		// Err should still return the underlying error
		require.Error(t, job.Err())

		// pool.Wait should succeed without error
		require.NoError(t, pool.Wait())
	})

	t.Run("Command WithIgnoreError propagates to Job", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		args := sampleCmd(t, "exit", "2")
		cmd := execpool.Cmd(args[0], args[1:]...).WithIgnoreError()
		job := pool.Push(cmd)
		require.True(t, job.IsIgnoreError())

		require.NoError(t, job.Wait())
		require.NoError(t, pool.Wait())
	})
}

func TestUnitJob_WaitResult(t *testing.T) {
	t.Run("WaitResult returns success result and nil error", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		args := sampleCmd(t, "echo", "wait-result-success")
		res, err := pool.Cmd(args[0], args[1:]...).WaitResult()

		require.NoError(t, err)
		require.NotNil(t, res)
		require.Equal(t, execpool.StatusCompleted, res.Status)
		require.NotNil(t, res.ExitCode)
		require.Equal(t, 0, *res.ExitCode)

		require.NoError(t, pool.Wait())
	})

	t.Run("WaitResult returns error and result on failure without failing pool", func(t *testing.T) {
		pool := execpool.New(t.Context(), execpool.Options{})
		defer func() { _ = pool.Close() }()

		args := sampleCmd(t, "exit", "42")
		res, err := pool.Cmd(args[0], args[1:]...).WaitResult()

		require.Error(t, err)
		require.NotNil(t, res)
		require.Equal(t, execpool.StatusFailed, res.Status)
		require.NotNil(t, res.ExitCode)
		require.Equal(t, 42, *res.ExitCode)

		// pool.Wait must succeed because WaitResult automatically marks the job as ignored
		require.NoError(t, pool.Wait())
	})
}




