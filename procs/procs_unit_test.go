package procs_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if procs.Init() {
		return
	}
	os.Exit(m.Run())
}

func init() {
	// Register virtual procs used across the integration tests
	procs.New("test-echo.llel", func() error {
		// Output all args separated by space to stdout
		if len(os.Args) > 1 {
			fmt.Println(strings.Join(os.Args[1:], " "))
		}
		return nil
	})

	procs.New("test-fail.llel", func() error {
		msg := "intentional test failure"
		if len(os.Args) > 1 {
			msg = os.Args[1]
		}
		return fmt.Errorf("%s", msg)
	})

	procs.New("test-panic.llel", func() error {
		panic("boom")
	})

	procs.New("test-pid.llel", func() error {
		fmt.Printf("PID:%d\n", os.Getpid())
		return nil
	})

	procs.New("test-env.llel", func() error {
		key := "TEST_PROC_VAR"
		if len(os.Args) > 1 {
			key = os.Args[1]
		}
		fmt.Printf("ENV:%s=%s\n", key, os.Getenv(key))
		return nil
	})

	procs.New("test-cwd.llel", func() error {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		fmt.Printf("CWD:%s\n", cwd)
		return nil
	})

	procs.New("test-sleep.llel", func() error {
		duration := 100 * time.Millisecond
		if len(os.Args) > 1 {
			if ms, err := strconv.Atoi(os.Args[1]); err == nil {
				duration = time.Duration(ms) * time.Millisecond
			}
		}
		time.Sleep(duration)
		return nil
	})

	procs.New("test-void-ok.llel", must.Catch(func() {
		fmt.Println("void ok output")
	}))

	procs.New("test-void-fail.llel", must.Catch(func() {
		panic(fmt.Errorf("void panic error"))
	}))
}

func TestUnitRegistry_Management(t *testing.T) {
	type testScenario struct {
		name      string
		action    func(t *testing.T, r *procs.Registry)
		wantPanic string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		reg := procs.NewRegistry()

		if s.wantPanic != "" {
			require.PanicsWithValue(t, s.wantPanic, func() {
				s.action(t, reg)
			})
			return
		}

		s.action(t, reg)
	}

	t.Run("Register and Get proc", func(t *testing.T) {
		check(t, testScenario{
			action: func(t *testing.T, r *procs.Registry) {
				dummy := func() error { return nil }
				p := r.New("my-task.llel", dummy)
				require.NotNil(t, p)
				require.Equal(t, "my-task.llel", p.Name)

				got, ok := r.Get("my-task.llel")
				require.True(t, ok)
				require.Equal(t, p, got)
				require.True(t, r.Has("my-task.llel"))
				require.True(t, r.HasProc("my-task.llel"))
			},
		})
	})

	t.Run("All returns registered procs", func(t *testing.T) {
		check(t, testScenario{
			action: func(t *testing.T, r *procs.Registry) {
				dummy := func() error { return nil }
				r.New("task1.llel", dummy)
				r.New("task2.llel", dummy)

				all := r.All()
				require.Len(t, all, 2)
			},
		})
	})

	t.Run("Reset clears registry", func(t *testing.T) {
		check(t, testScenario{
			action: func(t *testing.T, r *procs.Registry) {
				dummy := func() error { return nil }
				r.New("task.llel", dummy)
				require.True(t, r.Has("task.llel"))

				r.Reset()
				require.False(t, r.Has("task.llel"))
				require.Empty(t, r.All())
			},
		})
	})

	t.Run("Panics on nil Proc", func(t *testing.T) {
		check(t, testScenario{
			action: func(t *testing.T, r *procs.Registry) {
				r.Register(nil)
			},
			wantPanic: "procs: cannot register nil Proc",
		})
	})

	t.Run("Panics on empty name", func(t *testing.T) {
		check(t, testScenario{
			action: func(t *testing.T, r *procs.Registry) {
				r.New("", func() error { return nil })
			},
			wantPanic: "procs: Proc name cannot be empty",
		})
	})

	t.Run("Panics on nil MainFunc", func(t *testing.T) {
		check(t, testScenario{
			action: func(t *testing.T, r *procs.Registry) {
				r.New("nil.llel", nil)
			},
			wantPanic: "procs: Proc main func cannot be nil",
		})
	})

	t.Run("Panics on duplicate name registration", func(t *testing.T) {
		check(t, testScenario{
			action: func(t *testing.T, r *procs.Registry) {
				dummy := func() error { return nil }
				r.New("dup.llel", dummy)
				r.New("dup.llel", dummy)
			},
			wantPanic: `procs: "dup.llel" is already registered`,
		})
	})
}

func TestUnitProc_Methods(t *testing.T) {
	type testScenario struct {
		name    string
		pName   string
		pFunc   func() error
		args    []string
		wantErr bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		reg := procs.NewRegistry()
		p := reg.New(s.pName, s.pFunc)

		require.Equal(t, s.pName, p.Name)
		require.NotNil(t, p.Run)

		// Test Command()
		cmd := p.Command(s.args...)
		expectedCmd := append([]string{s.pName}, s.args...)
		require.Equal(t, expectedCmd, cmd.Cmd)

		// Test Args()
		require.Equal(t, expectedCmd, p.Args(s.args...))

		// Test Run()
		err := p.Run()
		if s.wantErr {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}
	}

	t.Run("Successful in-process run", func(t *testing.T) {
		check(t, testScenario{
			pName: "test-success.llel",
			pFunc: func() error { return nil },
			args:  []string{"--flag", "val"},
		})
	})

	t.Run("Failing in-process run", func(t *testing.T) {
		check(t, testScenario{
			pName:   "test-failure.llel",
			pFunc:   func() error { return fmt.Errorf("in-process error") },
			args:    nil,
			wantErr: true,
		})
	})
}

func TestUnitProc_ExecutionThroughExecpool(t *testing.T) {
	type testScenario struct {
		cmd        execpool.Command
		wantExit   int
		wantStdout string
		wantStderr string
		wantErr    bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		s.cmd.Stdout = &stdout
		s.cmd.Stderr = &stderr

		pool := execpool.New(context.Background(), execpool.Options{})
		job := pool.Push(s.cmd)
		err := pool.Wait()

		if s.wantErr {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}

		res, _ := job.Result()
		require.NotNil(t, res)
		require.NotNil(t, res.ExitCode)
		require.Equal(t, s.wantExit, *res.ExitCode)

		if s.wantStdout != "" {
			require.Contains(t, stdout.String(), s.wantStdout)
		}
		if s.wantStderr != "" {
			require.Contains(t, stderr.String(), s.wantStderr)
		}
	}

	t.Run("Executes test-echo.llel with arguments as real OS process", func(t *testing.T) {
		check(t, testScenario{
			cmd:        execpool.Cmd("test-echo.llel", "hello", "from", "virtual", "proc"),
			wantExit:   0,
			wantStdout: "hello from virtual proc\n",
		})
	})

	t.Run("Executes test-fail.llel returning error and non-zero exit code", func(t *testing.T) {
		check(t, testScenario{
			cmd:        execpool.Cmd("test-fail.llel", "custom-err-msg"),
			wantExit:   1,
			wantStderr: "custom-err-msg",
			wantErr:    true,
		})
	})

	t.Run("Executes test-panic.llel writing stack trace with exit code 2", func(t *testing.T) {
		check(t, testScenario{
			cmd:        execpool.Cmd("test-panic.llel"),
			wantExit:   2,
			wantStderr: "panic: boom",
			wantErr:    true,
		})
	})

	t.Run("Executes test-env.llel receiving environment variables", func(t *testing.T) {
		check(t, testScenario{
			cmd:        execpool.Cmd("test-env.llel", "CUSTOM_VAR").WithEnv("CUSTOM_VAR=my-val"),
			wantExit:   0,
			wantStdout: "ENV:CUSTOM_VAR=my-val\n",
		})
	})

	t.Run("Executes test-cwd.llel with custom working directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		realTmpDir, err := filepath.EvalSymlinks(tmpDir)
		require.NoError(t, err)

		check(t, testScenario{
			cmd:        execpool.Cmd("test-cwd.llel").WithDir(tmpDir),
			wantExit:   0,
			wantStdout: "CWD:" + realTmpDir,
		})
	})
}

func TestUnitProc_RealPIDIsolation(t *testing.T) {
	parentPID := os.Getpid()
	var stdout bytes.Buffer

	pool := execpool.New(context.Background(), execpool.Options{})
	job := pool.Push(execpool.Cmd("test-pid.llel").WithStdout(&stdout))
	require.NoError(t, pool.Wait())

	output := strings.TrimSpace(stdout.String())
	require.True(t, strings.HasPrefix(output, "PID:"))

	childPIDStr := strings.TrimPrefix(output, "PID:")
	childPID, err := strconv.Atoi(childPIDStr)
	require.NoError(t, err)

	// Child PID must be a distinct valid OS PID
	require.Positive(t, childPID)
	require.NotEqual(t, parentPID, childPID, "child virtual proc must run in its own distinct OS process")

	res, _ := job.Result()
	require.NotNil(t, res)
	require.Equal(t, execpool.StatusCompleted, res.Status)
}

func TestUnitProc_ExecutionThroughRunner(t *testing.T) {
	type testScenario struct {
		name     string
		runFunc  func(t *testing.T, r *execllel.Runner, out *bytes.Buffer)
		validate func(t *testing.T, out string)
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var out bytes.Buffer
		r := execllel.Prefixed(context.Background(), execllel.Options{
			Output: &out,
		})

		s.runFunc(t, r, &out)
		require.NoError(t, r.Wait())

		if s.validate != nil {
			s.validate(t, out.String())
		}
	}

	t.Run("Runs virtual proc with line-prefixed output capture", func(t *testing.T) {
		check(t, testScenario{
			runFunc: func(t *testing.T, r *execllel.Runner, out *bytes.Buffer) {
				r.Cmd("id:echo-proc", "test-echo.llel", "prefixed-message")
			},
			validate: func(t *testing.T, output string) {
				require.Contains(t, output, "echo-proc * * started")
				require.Contains(t, output, "echo-proc 1 - prefixed-message")
				require.Contains(t, output, "echo-proc * * completed")
			},
		})
	})

	t.Run("Runs virtual proc via p.Name field in r.Cmd", func(t *testing.T) {
		echoProc, ok := procs.Get("test-echo.llel")
		require.True(t, ok)

		check(t, testScenario{
			runFunc: func(t *testing.T, r *execllel.Runner, out *bytes.Buffer) {
				r.Cmd("id:echo-proc", echoProc.Name, "--force")
			},
			validate: func(t *testing.T, output string) {
				require.Contains(t, output, "echo-proc 1 - --force")
			},
		})
	})

	t.Run("Runs multiple virtual procs concurrently respecting pool concurrency", func(t *testing.T) {
		check(t, testScenario{
			runFunc: func(t *testing.T, r *execllel.Runner, out *bytes.Buffer) {
				var wg sync.WaitGroup
				for i := 1; i <= 3; i++ {
					wg.Add(1)
					id := fmt.Sprintf("proc-%d", i)
					r.Cmd(fmt.Sprintf("id:%s", id), "test-echo.llel", fmt.Sprintf("payload-%d", i))
				}
			},
			validate: func(t *testing.T, output string) {
				for i := 1; i <= 3; i++ {
					require.Contains(t, output, fmt.Sprintf("payload-%d", i))
				}
			},
		})
	})
}

func TestUnitProc_Timeout(t *testing.T) {
	pool := execpool.New(context.Background(), execpool.Options{})
	// Sleep for 2000ms but timeout after 50ms
	job := pool.Push(execpool.Cmd("test-sleep.llel", "2000").WithTimeout(50 * time.Millisecond))
	err := pool.Wait()

	require.Error(t, err)
	res, _ := job.Result()
	require.NotNil(t, res)
	require.Equal(t, execpool.StatusFailed, res.Status)
}

func TestUnitInit_Direct(t *testing.T) {
	type testScenario struct {
		name       string
		envVal     string
		procName   string
		procFunc   func() error
		wantInit   bool
		wantExit   int
		expectExit bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var exited bool
		var exitCode int

		restoreExit := procs.SetExitFuncForTesting(func(code int) {
			exited = true
			exitCode = code
		})
		defer restoreExit()

		if s.procName != "" && s.procFunc != nil {
			procs.New(s.procName, s.procFunc)
		}

		if s.envVal != "" {
			t.Setenv(procs.EnvProc, s.envVal)
		} else {
			require.NoError(t, os.Unsetenv(procs.EnvProc))
		}

		ran := procs.Init()
		require.Equal(t, s.wantInit, ran)
		require.Equal(t, s.expectExit, exited)
		if s.expectExit {
			require.Equal(t, s.wantExit, exitCode)
		}
	}

	t.Run("Returns false when EnvProc is unset", func(t *testing.T) {
		check(t, testScenario{
			envVal:     "",
			wantInit:   false,
			expectExit: false,
		})
	})

	t.Run("Exits with 127 when proc is not found in registry", func(t *testing.T) {
		check(t, testScenario{
			envVal:     "non-existent.llel",
			wantInit:   true,
			expectExit: true,
			wantExit:   127,
		})
	})

	t.Run("Exits with 0 on successful proc execution", func(t *testing.T) {
		check(t, testScenario{
			envVal:     "direct-ok.llel",
			procName:   "direct-ok.llel",
			procFunc:   func() error { return nil },
			wantInit:   true,
			expectExit: true,
			wantExit:   0,
		})
	})

	t.Run("Exits with 1 when proc returns error", func(t *testing.T) {
		check(t, testScenario{
			envVal:     "direct-err.llel",
			procName:   "direct-err.llel",
			procFunc:   func() error { return fmt.Errorf("direct error") },
			wantInit:   true,
			expectExit: true,
			wantExit:   1,
		})
	})

	t.Run("Exits with 2 when proc panics", func(t *testing.T) {
		check(t, testScenario{
			envVal:     "direct-panic.llel",
			procName:   "direct-panic.llel",
			procFunc:   func() error { panic("direct panic") },
			wantInit:   true,
			expectExit: true,
			wantExit:   2,
		})
	})
}

func TestUnitProc_VoidWithMustCatch(t *testing.T) {
	type testScenario struct {
		name      string
		fn        func()
		wantErr   bool
		errSubstr string
	}

	checkInProcess := func(t *testing.T, s testScenario) {
		t.Helper()
		reg := procs.NewRegistry()
		p := reg.New("test-v.llel", must.Catch(s.fn))

		err := p.Exec()
		if s.wantErr {
			require.Error(t, err)
			if s.errSubstr != "" {
				require.Contains(t, err.Error(), s.errSubstr)
			}
		} else {
			require.NoError(t, err)
		}
	}

	t.Run("Successful execution returns nil", func(t *testing.T) {
		checkInProcess(t, testScenario{
			fn: func() {},
		})
	})

	t.Run("Panic with error returns recovered error", func(t *testing.T) {
		checkInProcess(t, testScenario{
			fn: func() {
				panic(fmt.Errorf("underlying error"))
			},
			wantErr:   true,
			errSubstr: "underlying error",
		})
	})

	t.Run("Panic with string returns error with string", func(t *testing.T) {
		checkInProcess(t, testScenario{
			fn: func() {
				panic("string panic")
			},
			wantErr:   true,
			errSubstr: "string panic",
		})
	})

	t.Run("Panics on nil run func during New", func(t *testing.T) {
		reg := procs.NewRegistry()
		require.PanicsWithValue(t, "procs: Proc main func cannot be nil", func() {
			reg.New("nil.llel", nil)
		})
	})

	t.Run("Subprocess execution of void proc succeeding", func(t *testing.T) {
		var stdout bytes.Buffer
		pool := execpool.New(context.Background(), execpool.Options{})
		job := pool.Push(execpool.Cmd("test-void-ok.llel").WithStdout(&stdout))
		require.NoError(t, pool.Wait())

		res, err := job.Result()
		require.NoError(t, err)
		require.Equal(t, 0, *res.ExitCode)
		require.Contains(t, stdout.String(), "void ok output")
	})

	t.Run("Subprocess execution of void proc panicking with error exits 1", func(t *testing.T) {
		var stderr bytes.Buffer
		pool := execpool.New(context.Background(), execpool.Options{})
		job := pool.Push(execpool.Cmd("test-void-fail.llel").WithStderr(&stderr))
		err := pool.Wait()

		require.Error(t, err)
		res, _ := job.Result()
		require.Equal(t, 1, *res.ExitCode)
		require.Contains(t, stderr.String(), "void panic error")
	})
}

func TestUnitProcs_Register(t *testing.T) {
	t.Run("Register Proc with Run and Aliases", func(t *testing.T) {
		reg := procs.NewRegistry()
		p := reg.Register(&procs.Proc{
			Name:    "llels/test/echo.llel",
			Aliases: []string{"echo.llel"},
			Run: func() error {
				fmt.Println(strings.Join(os.Args[1:], " "))
				return nil
			},
		})

		require.Equal(t, "llels/test/echo.llel", p.Name)
		require.Equal(t, "llels/test/echo.llel", p.String())

		// Look up canonical name and alias
		p1, ok1 := reg.Get("llels/test/echo.llel")
		require.True(t, ok1)
		require.Equal(t, p, p1)

		p2, ok2 := reg.Get("echo.llel")
		require.True(t, ok2)
		require.Equal(t, "echo.llel", p2.Name)

		// Test direct in-process Exec
		require.NoError(t, p.Exec())

		// Test Command builder
		cmd := p.Command("id:my-id", "arg1")
		require.Equal(t, "my-id", cmd.ID)
		require.Equal(t, "llels/test/echo.llel", cmd.Cmd[0])
		require.Equal(t, "arg1", cmd.Cmd[1])
	})
}
