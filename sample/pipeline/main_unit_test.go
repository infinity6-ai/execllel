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
		cfg         PipelineConfig
		wantErr     bool
		errContains string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		ctx := context.Background()
		err := RunBuild(ctx, s.cfg)
		if s.wantErr {
			require.Error(t, err)
			if s.errContains != "" {
				require.Contains(t, err.Error(), s.errContains)
			}
			return
		}
		require.NoError(t, err)
	}

	t.Run("Successful pipeline run with mock commands", func(t *testing.T) {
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
			wantErr: false,
		})
	})

	t.Run("Clean stage failure halts pipeline", func(t *testing.T) {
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
			wantErr:     true,
			errContains: "stage [clean] failed",
		})
	})

	t.Run("Tidy stage failure halts pipeline", func(t *testing.T) {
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
			wantErr:     true,
			errContains: "stage [tidy] failed",
		})
	})

	t.Run("Verification stage failure halts pipeline", func(t *testing.T) {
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
			wantErr:     true,
			errContains: "stage [verification] failed",
		})
	})

	t.Run("Compilation stage failure halts pipeline", func(t *testing.T) {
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
			wantErr:     true,
			errContains: "stage [compilation] failed",
		})
	})

	t.Run("Package stage failure halts pipeline", func(t *testing.T) {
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
			wantErr:     true,
			errContains: "stage [package] failed",
		})
	})
}
