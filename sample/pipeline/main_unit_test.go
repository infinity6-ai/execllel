package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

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
		tmpDir, err := os.MkdirTemp("", "sample-build-test-*")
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

func TestUnitRunBuild(t *testing.T) {
	type testScenario struct {
		cfg          PipelineConfig
		wantPanics   bool
		panicContent string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		ctx := context.Background()
		if s.wantPanics {
			var caught any
			require.Panics(t, func() {
				defer func() {
					if r := recover(); r != nil {
						caught = r
						panic(r) // re-panic so require.Panics succeeds
					}
				}()
				RunBuild(ctx, s.cfg)
			})
			if s.panicContent != "" {
				err, ok := caught.(error)
				require.True(t, ok, "panic value must be an error")
				require.Contains(t, err.Error(), s.panicContent)
			}
			return
		}
		require.NotPanics(t, func() {
			RunBuild(ctx, s.cfg)
		})
	}

	t.Run("Successful pipeline run with mock commands does not panic", func(t *testing.T) {
		check(t, testScenario{
			cfg: PipelineConfig{
				MaxConcurrency: 2,
				CleanCmd:       sampleCmd(t, "echo", "cleaned"),
				TidyCmd:        sampleCmd(t, "echo", "tidied"),
				TestCmd:        sampleCmd(t, "echo", "tested"),
				LintCmd:        sampleCmd(t, "echo", "linted"),
				BuildLinuxCmd:  sampleCmd(t, "echo", "built-linux"),
				BuildDarwinCmd: sampleCmd(t, "echo", "built-darwin"),
				BuildWinCmd:    sampleCmd(t, "echo", "built-win"),
				PackageCmd:     sampleCmd(t, "echo", "packaged"),
			},
			wantPanics: false,
		})
	})

	t.Run("Clean stage failure panics immediately via MustWait", func(t *testing.T) {
		check(t, testScenario{
			cfg: PipelineConfig{
				MaxConcurrency: 2,
				CleanCmd:       sampleCmd(t, "exit", "1"),
				TidyCmd:        sampleCmd(t, "echo", "tidied"),
				TestCmd:        sampleCmd(t, "echo", "tested"),
				LintCmd:        sampleCmd(t, "echo", "linted"),
				BuildLinuxCmd:  sampleCmd(t, "echo", "built-linux"),
				BuildDarwinCmd: sampleCmd(t, "echo", "built-darwin"),
				BuildWinCmd:    sampleCmd(t, "echo", "built-win"),
				PackageCmd:     sampleCmd(t, "echo", "packaged"),
			},
			wantPanics:   true,
			panicContent: "exit status 1",
		})
	})

	t.Run("Tidy stage failure panics immediately via MustWait", func(t *testing.T) {
		check(t, testScenario{
			cfg: PipelineConfig{
				MaxConcurrency: 2,
				CleanCmd:       sampleCmd(t, "echo", "cleaned"),
				TidyCmd:        sampleCmd(t, "exit", "2"),
				TestCmd:        sampleCmd(t, "echo", "tested"),
				LintCmd:        sampleCmd(t, "echo", "linted"),
				BuildLinuxCmd:  sampleCmd(t, "echo", "built-linux"),
				BuildDarwinCmd: sampleCmd(t, "echo", "built-darwin"),
				BuildWinCmd:    sampleCmd(t, "echo", "built-win"),
				PackageCmd:     sampleCmd(t, "echo", "packaged"),
			},
			wantPanics:   true,
			panicContent: "exit status 2",
		})
	})

	t.Run("Verification stage failure panics immediately via MustWaitAll", func(t *testing.T) {
		check(t, testScenario{
			cfg: PipelineConfig{
				MaxConcurrency: 2,
				CleanCmd:       sampleCmd(t, "echo", "cleaned"),
				TidyCmd:        sampleCmd(t, "echo", "tidied"),
				TestCmd:        sampleCmd(t, "exit", "3"),
				LintCmd:        sampleCmd(t, "echo", "linted"),
				BuildLinuxCmd:  sampleCmd(t, "echo", "built-linux"),
				BuildDarwinCmd: sampleCmd(t, "echo", "built-darwin"),
				BuildWinCmd:    sampleCmd(t, "echo", "built-win"),
				PackageCmd:     sampleCmd(t, "echo", "packaged"),
			},
			wantPanics:   true,
			panicContent: "exit status 3",
		})
	})

	t.Run("Compilation stage failure panics immediately via MustWaitAll", func(t *testing.T) {
		check(t, testScenario{
			cfg: PipelineConfig{
				MaxConcurrency: 2,
				CleanCmd:       sampleCmd(t, "echo", "cleaned"),
				TidyCmd:        sampleCmd(t, "echo", "tidied"),
				TestCmd:        sampleCmd(t, "echo", "tested"),
				LintCmd:        sampleCmd(t, "echo", "linted"),
				BuildLinuxCmd:  sampleCmd(t, "echo", "built-linux"),
				BuildDarwinCmd: sampleCmd(t, "exit", "4"),
				BuildWinCmd:    sampleCmd(t, "echo", "built-win"),
				PackageCmd:     sampleCmd(t, "echo", "packaged"),
			},
			wantPanics:   true,
			panicContent: "exit status 4",
		})
	})

	t.Run("Package stage failure panics immediately via MustWait", func(t *testing.T) {
		check(t, testScenario{
			cfg: PipelineConfig{
				MaxConcurrency: 2,
				CleanCmd:       sampleCmd(t, "echo", "cleaned"),
				TidyCmd:        sampleCmd(t, "echo", "tidied"),
				TestCmd:        sampleCmd(t, "echo", "tested"),
				LintCmd:        sampleCmd(t, "echo", "linted"),
				BuildLinuxCmd:  sampleCmd(t, "echo", "built-linux"),
				BuildDarwinCmd: sampleCmd(t, "echo", "built-darwin"),
				BuildWinCmd:    sampleCmd(t, "echo", "built-win"),
				PackageCmd:     sampleCmd(t, "exit", "5"),
			},
			wantPanics:   true,
			panicContent: "exit status 5",
		})
	})
}
