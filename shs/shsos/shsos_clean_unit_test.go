package shsos_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	shsos "github.com/infinity6-ai/execllel/shs/shsos"
	"github.com/stretchr/testify/require"
)

func TestUnitShsos_Clean(t *testing.T) {
	type testScenario struct {
		setup    func(t *testing.T, root string)
		args     func(root string) []string
		validate func(t *testing.T, root string)
		wantErr  bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		root := t.TempDir()
		if s.setup != nil {
			s.setup(t, root)
		}

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		args := s.args(root)
		job := shsos.Clean.Cmd(runner, args...)
		err := job.Wait()
		if s.wantErr {
			require.Error(t, err)
			return
		}
		require.NoError(t, err)
		if s.validate != nil {
			s.validate(t, root)
		}
	}

	t.Run("Recursively remove matching files", func(t *testing.T) {
		check(t, testScenario{
			setup: func(t *testing.T, root string) {
				require.NoError(t, os.MkdirAll(filepath.Join(root, "a", "b"), 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(root, "file.tmp"), []byte("1"), 0o644))
				require.NoError(t, os.WriteFile(filepath.Join(root, "a", "b", "nested.tmp"), []byte("2"), 0o644))
				require.NoError(t, os.WriteFile(filepath.Join(root, "a", "keep.txt"), []byte("keep"), 0o644))
			},
			args: func(root string) []string {
				return []string{"--dir", root, "*.tmp"}
			},
			validate: func(t *testing.T, root string) {
				require.NoFileExists(t, filepath.Join(root, "file.tmp"))
				require.NoFileExists(t, filepath.Join(root, "a", "b", "nested.tmp"))
				require.FileExists(t, filepath.Join(root, "a", "keep.txt"))
			},
		})
	})

	t.Run("Recursively remove matching directories", func(t *testing.T) {
		check(t, testScenario{
			setup: func(t *testing.T, root string) {
				dir1 := filepath.Join(root, "node_modules")
				dir2 := filepath.Join(root, "sub", "node_modules")
				require.NoError(t, os.MkdirAll(dir1, 0o755))
				require.NoError(t, os.MkdirAll(dir2, 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(dir1, "pkg.json"), []byte("{}"), 0o644))
				require.NoError(t, os.WriteFile(filepath.Join(root, "sub", "keep.go"), []byte("package sub"), 0o644))
			},
			args: func(root string) []string {
				return []string{"-C", root, "node_modules"}
			},
			validate: func(t *testing.T, root string) {
				require.NoDirExists(t, filepath.Join(root, "node_modules"))
				require.NoDirExists(t, filepath.Join(root, "sub", "node_modules"))
				require.FileExists(t, filepath.Join(root, "sub", "keep.go"))
			},
		})
	})

	t.Run("Do not delete .git directory or files within it", func(t *testing.T) {
		check(t, testScenario{
			setup: func(t *testing.T, root string) {
				gitDir := filepath.Join(root, ".git")
				require.NoError(t, os.MkdirAll(gitDir, 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(gitDir, "HEAD.tmp"), []byte("ref"), 0o644))
				require.NoError(t, os.WriteFile(filepath.Join(root, "app.tmp"), []byte("tmp"), 0o644))
			},
			args: func(root string) []string {
				return []string{"--dir", root, "*.tmp"}
			},
			validate: func(t *testing.T, root string) {
				require.DirExists(t, filepath.Join(root, ".git"))
				require.FileExists(t, filepath.Join(root, ".git", "HEAD.tmp"))
				require.NoFileExists(t, filepath.Join(root, "app.tmp"))
			},
		})
	})

	t.Run("Dry-run leaves matching files untouched", func(t *testing.T) {
		check(t, testScenario{
			setup: func(t *testing.T, root string) {
				require.NoError(t, os.WriteFile(filepath.Join(root, "preserve.tmp"), []byte("data"), 0o644))
			},
			args: func(root string) []string {
				return []string{"--dir", root, "--dry-run", "*.tmp"}
			},
			validate: func(t *testing.T, root string) {
				require.FileExists(t, filepath.Join(root, "preserve.tmp"))
			},
		})
	})

	t.Run("Missing arguments fails with error", func(t *testing.T) {
		check(t, testScenario{
			args: func(root string) []string {
				return []string{"--dir", root}
			},
			wantErr: true,
		})
	})

	t.Run("Clean.Command returns unsubmitted command", func(t *testing.T) {
		cmd := shsos.Clean.Command("-C", "/tmp", "*.tmp")
		require.Equal(t, "shs/os/clean.llel", cmd.Cmd[0])
		require.Equal(t, []string{"shs/os/clean.llel", "-C", "/tmp", "*.tmp"}, cmd.Cmd)
	})
}
