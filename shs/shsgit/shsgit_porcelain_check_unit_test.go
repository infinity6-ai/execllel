package shsgit_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	shsgit "github.com/infinity6-ai/execllel/shs/shsgit"
	"github.com/stretchr/testify/require"
)

func createTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	cmd := exec.Command("git", "init")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "config", "user.name", "test-user")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "config", "user.email", "test@test.local")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())

	readme := filepath.Join(dir, "README.md")
	require.NoError(t, os.WriteFile(readme, []byte("initial\n"), 0o644))

	cmd = exec.Command("git", "add", "README.md")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "commit", "-m", "initial commit")
	cmd.Dir = dir
	require.NoError(t, cmd.Run())

	return dir
}

func TestUnitShsgit_PorcelainCheck(t *testing.T) {
	type testScenario struct {
		setup   func(t *testing.T, dir string)
		args    func(dir string) []string
		wantErr bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		dir := createTestRepo(t)
		if s.setup != nil {
			s.setup(t, dir)
		}

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		args := s.args(dir)
		job := shsgit.PorcelainCheck.Cmd(runner, args...)
		err := job.Wait()
		if s.wantErr {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}
	}

	t.Run("Clean working tree succeeds", func(t *testing.T) {
		check(t, testScenario{
			args: func(dir string) []string {
				return []string{"--dir", dir}
			},
			wantErr: false,
		})
	})

	t.Run("Untracked file fails", func(t *testing.T) {
		check(t, testScenario{
			setup: func(t *testing.T, dir string) {
				newFile := filepath.Join(dir, "untracked.txt")
				require.NoError(t, os.WriteFile(newFile, []byte("hello"), 0o644))
			},
			args: func(dir string) []string {
				return []string{"--dir", dir}
			},
			wantErr: true,
		})
	})

	t.Run("Modified tracked file fails", func(t *testing.T) {
		check(t, testScenario{
			setup: func(t *testing.T, dir string) {
				readme := filepath.Join(dir, "README.md")
				require.NoError(t, os.WriteFile(readme, []byte("modified\n"), 0o644))
			},
			args: func(dir string) []string {
				return []string{"-C", dir}
			},
			wantErr: true,
		})
	})

	t.Run("Staged change fails", func(t *testing.T) {
		check(t, testScenario{
			setup: func(t *testing.T, dir string) {
				readme := filepath.Join(dir, "README.md")
				require.NoError(t, os.WriteFile(readme, []byte("staged\n"), 0o644))
				cmd := exec.Command("git", "add", "README.md")
				cmd.Dir = dir
				require.NoError(t, cmd.Run())
			},
			args: func(dir string) []string {
				return []string{dir}
			},
			wantErr: true,
		})
	})

	t.Run("Unknown flag returns error", func(t *testing.T) {
		check(t, testScenario{
			args: func(dir string) []string {
				return []string{"--unknown-flag"}
			},
			wantErr: true,
		})
	})

	t.Run("PorcelainCheck.Command returns unsubmitted command", func(t *testing.T) {
		cmd := shsgit.PorcelainCheck.Command("--dir", "/tmp/test")
		require.Equal(t, "shs/git/porcelain-check.llel", cmd.Cmd[0])
		require.Equal(t, []string{"shs/git/porcelain-check.llel", "--dir", "/tmp/test"}, cmd.Cmd)
	})
}
