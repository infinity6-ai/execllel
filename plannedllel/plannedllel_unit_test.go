package plannedllel_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/plannedllel"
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
		tmpDir, err := os.MkdirTemp("", "plannedllel-sample-*")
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

func TestUnitPlannedllel_Run(t *testing.T) {
	type testScenario struct {
		plan        plannedllel.Plan
		wantErr     bool
		errContains string
		verify      func(t *testing.T, plan *plannedllel.Plan)
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		procpool.ResetDefault()
		t.Setenv(procpool.EnvMaxProcs, "")
		ctx := t.Context()

		err := plannedllel.Run(ctx, &s.plan)
		if s.wantErr {
			require.Error(t, err)
			if s.errContains != "" {
				require.Contains(t, err.Error(), s.errContains)
			}
		} else {
			require.NoError(t, err)
		}

		if s.verify != nil {
			s.verify(t, &s.plan)
		}
	}

	t.Run("Executes empty plan without error", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{
				Commands: []plannedllel.Command{},
			},
			wantErr: false,
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Empty(t, plan.Results)
			},
		})
	})

	t.Run("Executes sequential chain successfully", func(t *testing.T) {
		var outputBuf bytes.Buffer
		check(t, testScenario{
			plan: plannedllel.Plan{
				BeforeProcess: func(cmd *plannedllel.Command) error {
					cmd.Command.Stdout = &outputBuf
					return nil
				},
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "c1", Cmd: sampleCmd(t, "echo", "step1")}},
					{Command: execpool.Command{ID: "c2", Cmd: sampleCmd(t, "echo", "step2")}},
				},
			},
			wantErr: false,
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Len(t, plan.Results, 2)
				require.False(t, plan.Results[0].IsSkipped)
				require.Equal(t, execpool.StatusCompleted, plan.Results[0].Result.Status)
				require.False(t, plan.Results[1].IsSkipped)
				require.Equal(t, execpool.StatusCompleted, plan.Results[1].Result.Status)
				require.Contains(t, outputBuf.String(), "step1")
				require.Contains(t, outputBuf.String(), "step2")
			},
		})
	})

	t.Run("Executes diamond fork-join DAG respecting dependencies", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{
				MaxConcurrency: 4,
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "setup", Cmd: sampleCmd(t, "echo", "setup")}},
					{Command: execpool.Command{ID: "fe", Cmd: sampleCmd(t, "echo", "fe")}},
					{
						Command:      execpool.Command{ID: "be", Cmd: sampleCmd(t, "echo", "be")},
						Dependencies: []string{"setup"},
					},
					{
						Command:      execpool.Command{ID: "deploy", Cmd: sampleCmd(t, "echo", "deploy")},
						Dependencies: []string{"fe", "be"},
					},
				},
			},
			wantErr: false,
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Len(t, plan.Results, 4)
				for _, res := range plan.Results {
					require.False(t, res.IsSkipped)
					require.Equal(t, execpool.StatusCompleted, res.Result.Status)
				}
			},
		})
	})

	t.Run("Cascading skip when upstream dependency fails", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "failing-step", Cmd: sampleCmd(t, "exit", "42")}},
					{Command: execpool.Command{ID: "dependent-step", Cmd: sampleCmd(t, "echo", "should-skip")}},
					{
						Command:      execpool.Command{ID: "independent-step", Cmd: sampleCmd(t, "echo", "independent")},
						Dependencies: []string{"-"},
					},
				},
			},
			wantErr:     true,
			errContains: "exited with code 42",
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Len(t, plan.Results, 3)

				// failing-step ran and failed
				require.False(t, plan.Results[0].IsSkipped)
				require.Equal(t, execpool.StatusFailed, plan.Results[0].Result.Status)
				require.Equal(t, 42, *plan.Results[0].Result.ExitCode)

				// dependent-step was skipped
				require.True(t, plan.Results[1].IsSkipped)
				require.Nil(t, plan.Results[1].Result)

				// independent-step ran concurrently and completed
				require.False(t, plan.Results[2].IsSkipped)
				require.Equal(t, execpool.StatusCompleted, plan.Results[2].Result.Status)
			},
		})
	})

	t.Run("Static IgnoreError allows dependent steps to execute", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{
				Commands: []plannedllel.Command{
					{
						Command:     execpool.Command{ID: "opt-step", Cmd: sampleCmd(t, "exit", "1")},
						IgnoreError: true, // Non-fatal step
					},
					{
						Command: execpool.Command{ID: "next-step", Cmd: sampleCmd(t, "echo", "runs-anyway")},
					},
				},
			},
			wantErr: false,
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Len(t, plan.Results, 2)
				require.False(t, plan.Results[0].IsSkipped)
				require.Equal(t, execpool.StatusFailed, plan.Results[0].Result.Status)

				require.False(t, plan.Results[1].IsSkipped)
				require.Equal(t, execpool.StatusCompleted, plan.Results[1].Result.Status)
			},
		})
	})

	t.Run("Dynamic AfterProcess ignores error and allows dependents to run", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{
				AfterProcess: func(res *plannedllel.Result) (bool, error) {
					if res.Command.Command.ID == "grep-sim" && res.Result != nil && res.Result.ExitCode != nil && *res.Result.ExitCode == 1 {
						return true, nil // Ignore exit code 1
					}
					return false, nil
				},
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "grep-sim", Cmd: sampleCmd(t, "exit", "1")}},
					{Command: execpool.Command{ID: "consumer", Cmd: sampleCmd(t, "echo", "consumer-ran")}},
				},
			},
			wantErr: false,
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Len(t, plan.Results, 2)
				require.False(t, plan.Results[1].IsSkipped)
				require.Equal(t, execpool.StatusCompleted, plan.Results[1].Result.Status)
			},
		})
	})

	t.Run("BeforeProcess error aborts process and fails plan", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{
				BeforeProcess: func(cmd *plannedllel.Command) error {
					if cmd.Command.ID == "bad-setup" {
						return fmt.Errorf("credential lookup failure")
					}
					return nil
				},
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "bad-setup", Cmd: sampleCmd(t, "echo", "never")}},
					{Command: execpool.Command{ID: "downstream", Cmd: sampleCmd(t, "echo", "never")}},
				},
			},
			wantErr:     true,
			errContains: "credential lookup failure",
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Len(t, plan.Results, 2)
				require.False(t, plan.Results[0].IsSkipped)
				require.Equal(t, execpool.StatusFailed, plan.Results[0].Result.Status)
				require.Contains(t, plan.Results[0].Result.ErrMessage, "credential lookup failure")

				require.True(t, plan.Results[1].IsSkipped)
			},
		})
	})

	t.Run("Cascades BaseDir and Env from plan to commands", func(t *testing.T) {
		var outputBuf bytes.Buffer
		check(t, testScenario{
			plan: plannedllel.Plan{
				Env: []string{"PLANNED_TEST_ENV=hello-from-plan"},
				BeforeProcess: func(cmd *plannedllel.Command) error {
					cmd.Command.Stdout = &outputBuf
					return nil
				},
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "env-test", Cmd: sampleCmd(t, "env", "PLANNED_TEST_ENV")}},
				},
			},
			wantErr: false,
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Contains(t, outputBuf.String(), "hello-from-plan")
			},
		})
	})

	t.Run("BeforeProcess returning ErrSkip cleanly skips command without failing plan", func(t *testing.T) {
		check(t, testScenario{
			plan: plannedllel.Plan{
				BeforeProcess: func(cmd *plannedllel.Command) error {
					if cmd.Command.ID == "skip-me" {
						return plannedllel.ErrSkip
					}
					return nil
				},
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "run-me", Cmd: sampleCmd(t, "echo", "executed")}},
					{
						Command:      execpool.Command{ID: "skip-me", Cmd: sampleCmd(t, "echo", "never")},
						Dependencies: []string{"-"},
					},
				},
			},
			wantErr: false,
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Len(t, plan.Results, 2)
				require.False(t, plan.Results[0].IsSkipped)
				require.Equal(t, execpool.StatusCompleted, plan.Results[0].Result.Status)

				require.True(t, plan.Results[1].IsSkipped)
				require.Nil(t, plan.Results[1].Result)
			},
		})
	})

	t.Run("Fail-fast can be implemented dynamically via ErrSkip in callbacks", func(t *testing.T) {
		var fastFailMu sync.Mutex
		var fastFailed bool

		check(t, testScenario{
			plan: plannedllel.Plan{
				BeforeProcess: func(cmd *plannedllel.Command) error {
					fastFailMu.Lock()
					failed := fastFailed
					fastFailMu.Unlock()
					if failed {
						return plannedllel.ErrSkip
					}
					return nil
				},
				AfterProcess: func(res *plannedllel.Result) (bool, error) {
					if res.Result != nil && res.Result.Status != execpool.StatusCompleted && !res.Command.IgnoreError {
						fastFailMu.Lock()
						fastFailed = true
						fastFailMu.Unlock()
					}
					return false, nil
				},
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "f1", Cmd: sampleCmd(t, "exit", "1")}},
					{
						Command:      execpool.Command{ID: "running-sibling", Cmd: sampleCmd(t, "sleep", "150ms")},
						Dependencies: []string{"-"},
					},
					{
						Command:      execpool.Command{ID: "unstarted-task", Cmd: sampleCmd(t, "echo", "never")},
						Dependencies: []string{"running-sibling"},
					},
				},
			},
			wantErr: true,
			verify: func(t *testing.T, plan *plannedllel.Plan) {
				require.Len(t, plan.Results, 3)

				require.False(t, plan.Results[0].IsSkipped)
				require.Equal(t, execpool.StatusFailed, plan.Results[0].Result.Status)

				require.False(t, plan.Results[1].IsSkipped)
				require.Equal(t, execpool.StatusCompleted, plan.Results[1].Result.Status)

				require.True(t, plan.Results[2].IsSkipped)
				require.Nil(t, plan.Results[2].Result)
			},
		})
	})
}

func TestUnitPlannedllel_MustRun(t *testing.T) {
	type testScenario struct {
		plan        *plannedllel.Plan
		wantPanic   bool
		panicSubstr string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		if s.wantPanic {
			var caught any
			require.Panics(t, func() {
				defer func() {
					if r := recover(); r != nil {
						caught = r
						panic(r)
					}
				}()
				plannedllel.MustRun(t.Context(), s.plan)
			})
			err, ok := caught.(error)
			require.True(t, ok)
			require.Contains(t, err.Error(), s.panicSubstr)
			return
		}

		require.NotPanics(t, func() {
			plannedllel.MustRun(t.Context(), s.plan)
		})
	}

	t.Run("Successful plan does not panic", func(t *testing.T) {
		check(t, testScenario{
			plan: &plannedllel.Plan{
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "echo", Cmd: sampleCmd(t, "echo", "ok")}},
				},
			},
			wantPanic: false,
		})
	})

	t.Run("Failing plan panics with execution error", func(t *testing.T) {
		check(t, testScenario{
			plan: &plannedllel.Plan{
				Commands: []plannedllel.Command{
					{Command: execpool.Command{ID: "fail", Cmd: sampleCmd(t, "exit", "3")}},
				},
			},
			wantPanic:   true,
			panicSubstr: "exited with code 3",
		})
	})
}

