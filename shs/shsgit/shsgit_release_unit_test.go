package shsgit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	shsgit "github.com/infinity6-ai/execllel/shs/shsgit"
	"github.com/stretchr/testify/require"
)

func setupMockGh(t *testing.T, releaseExists bool) (mockBinDir string, logFile string) {
	t.Helper()
	tmpDir := t.TempDir()
	logFile = filepath.Join(tmpDir, "gh_calls.log")

	mockScript := filepath.Join(tmpDir, "gh")
	content := "#!/bin/sh\n" +
		"echo \"$@\" >> \"" + logFile + "\"\n" +
		"case \"$1\" in\n" +
		"  release)\n" +
		"    case \"$2\" in\n" +
		"      view)\n"
	if releaseExists {
		content += "        exit 0\n"
	} else {
		content += "        exit 1\n"
	}
	content += "        ;;\n" +
		"      create|upload)\n" +
		"        exit 0\n" +
		"        ;;\n" +
		"    esac\n" +
		"    ;;\n" +
		"esac\n" +
		"exit 0\n"

	require.NoError(t, os.WriteFile(mockScript, []byte(content), 0o755))
	return tmpDir, logFile
}

func TestUnitShsgit_Release(t *testing.T) {
	type testScenario struct {
		releaseExists bool
		args          []string
		wantErr       bool
		wantCall      string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		mockDir, logFile := setupMockGh(t, s.releaseExists)
		customPath := mockDir + string(filepath.ListSeparator) + os.Getenv("PATH")

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		cmd := shsgit.Release.Command(s.args...).WithEnv("PATH=" + customPath)
		job := runner.Push(cmd)
		err := job.Wait()

		if s.wantErr {
			require.Error(t, err)
			return
		}

		require.NoError(t, err)
		if s.wantCall != "" {
			logs, readErr := os.ReadFile(logFile)
			require.NoError(t, readErr)
			require.Contains(t, strings.TrimSpace(string(logs)), s.wantCall)
		}
	}

	t.Run("Missing tag returns error", func(t *testing.T) {
		check(t, testScenario{
			args:    []string{},
			wantErr: true,
		})
	})

	t.Run("Creates release when tag does not exist", func(t *testing.T) {
		check(t, testScenario{
			releaseExists: false,
			args:          []string{"v1.0.0", "--title", "Release 1.0.0", "--generate-notes"},
			wantCall:      "release create v1.0.0 --title Release 1.0.0 --generate-notes",
		})
	})

	t.Run("Uploads assets when release already exists", func(t *testing.T) {
		tmpFile := filepath.Join(t.TempDir(), "asset.tar.gz")
		require.NoError(t, os.WriteFile(tmpFile, []byte("data"), 0o644))

		check(t, testScenario{
			releaseExists: true,
			args:          []string{"v1.0.0", tmpFile},
			wantCall:      "release upload v1.0.0 --clobber " + tmpFile,
		})
	})

	t.Run("Creates draft and prerelease with files", func(t *testing.T) {
		tmpFile := filepath.Join(t.TempDir(), "artifact.whl")
		require.NoError(t, os.WriteFile(tmpFile, []byte("data"), 0o644))

		check(t, testScenario{
			releaseExists: false,
			args:          []string{"v2.0.0-rc1", "--draft", "--prerelease", tmpFile},
			wantCall:      "release create v2.0.0-rc1 --draft --prerelease " + tmpFile,
		})
	})
}
