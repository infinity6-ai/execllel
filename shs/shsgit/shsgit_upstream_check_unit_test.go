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

func createRepoWithUpstream(t *testing.T) string {
	t.Helper()
	remoteDir := t.TempDir()
	cmd := exec.Command("git", "init", "--bare")
	cmd.Dir = remoteDir
	require.NoError(t, cmd.Run())

	parentDir := t.TempDir()
	localDir := filepath.Join(parentDir, "local")
	cmd = exec.Command("git", "clone", remoteDir, localDir)
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "config", "user.name", "test-user")
	cmd.Dir = localDir
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "config", "user.email", "test@test.local")
	cmd.Dir = localDir
	require.NoError(t, cmd.Run())

	readme := filepath.Join(localDir, "README.md")
	require.NoError(t, os.WriteFile(readme, []byte("initial\n"), 0o644))

	cmd = exec.Command("git", "add", "README.md")
	cmd.Dir = localDir
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "commit", "-m", "initial commit")
	cmd.Dir = localDir
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "push", "-u", "origin", "HEAD")
	cmd.Dir = localDir
	require.NoError(t, cmd.Run())

	return localDir
}

func TestUnitShsgit_UpstreamCheck(t *testing.T) {
	type testScenario struct {
		repo    func(t *testing.T) string
		setup   func(t *testing.T, dir string)
		args    func(dir string) []string
		wantErr bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		dir := s.repo(t)
		if s.setup != nil {
			s.setup(t, dir)
		}

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		args := s.args(dir)
		job := shsgit.UpstreamCheck.Cmd(runner, args...)
		err := job.Wait()
		if s.wantErr {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}
	}

	t.Run("No upstream tracking branch configured succeeds", func(t *testing.T) {
		check(t, testScenario{
			repo: createTestRepo,
			args: func(dir string) []string {
				return []string{"--dir", dir}
			},
			wantErr: false,
		})
	})

	t.Run("In sync with upstream tracking branch succeeds", func(t *testing.T) {
		check(t, testScenario{
			repo: createRepoWithUpstream,
			args: func(dir string) []string {
				return []string{"--dir", dir}
			},
			wantErr: false,
		})
	})

	t.Run("Unpushed commits relative to upstream fails", func(t *testing.T) {
		check(t, testScenario{
			repo: createRepoWithUpstream,
			setup: func(t *testing.T, dir string) {
				readme := filepath.Join(dir, "README.md")
				require.NoError(t, os.WriteFile(readme, []byte("new commit\n"), 0o644))

				cmd := exec.Command("git", "commit", "-am", "second commit")
				cmd.Dir = dir
				require.NoError(t, cmd.Run())
			},
			args: func(dir string) []string {
				return []string{"-C", dir}
			},
			wantErr: true,
		})
	})

	t.Run("Unknown flag returns error", func(t *testing.T) {
		check(t, testScenario{
			repo: createTestRepo,
			args: func(dir string) []string {
				return []string{"--unknown-flag"}
			},
			wantErr: true,
		})
	})

	t.Run("UpstreamCheck.Command returns unsubmitted command", func(t *testing.T) {
		cmd := shsgit.UpstreamCheck.Command("--dir", "/tmp/test")
		require.Equal(t, "shs/git/upstream-check.llel", cmd.Cmd[0])
		require.Equal(t, []string{"shs/git/upstream-check.llel", "--dir", "/tmp/test"}, cmd.Cmd)
	})
}
