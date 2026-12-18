package ghrelease_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infinity6-ai/execllel/_build/internal/ghrelease"
	"github.com/infinity6-ai/execllel/execz"
	"github.com/stretchr/testify/require"
)

func TestUnitGhrelease_CollectAssets(t *testing.T) {
	t.Parallel()
	type testScenario struct {
		setupDist   func(string)
		setupRepo   func(string)
		wantCount   int
		wantErr     bool
		errMsg      string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		tmpDir := t.TempDir()
		distDir := filepath.Join(tmpDir, "target", "dist")
		require.NoError(t, os.MkdirAll(distDir, 0755))

		if s.setupDist != nil {
			s.setupDist(distDir)
		}
		if s.setupRepo != nil {
			s.setupRepo(tmpDir)
		}

		assets, err := ghrelease.CollectAssets(distDir, tmpDir)
		if s.wantErr {
			require.Error(t, err)
			if s.errMsg != "" {
				require.Contains(t, err.Error(), s.errMsg)
			}
			return
		}
		require.NoError(t, err)
		require.Len(t, assets, s.wantCount)
	}

	t.Run("Fails when dist directory is empty", func(t *testing.T) {
		check(t, testScenario{
			wantCount: 0,
			wantErr:   true,
			errMsg:    "no release assets found",
		})
	})

	t.Run("Collects all non-hidden files in dist directory", func(t *testing.T) {
		check(t, testScenario{
			setupDist: func(distDir string) {
				require.NoError(t, os.WriteFile(filepath.Join(distDir, "file1.tar.gz"), []byte("data"), 0644))
				require.NoError(t, os.WriteFile(filepath.Join(distDir, "file2.sha256.txt"), []byte("data"), 0644))
				require.NoError(t, os.WriteFile(filepath.Join(distDir, ".hidden"), []byte("data"), 0644))
			},
			wantCount: 2,
		})
	})

	t.Run("Includes install.sh if present in repo root", func(t *testing.T) {
		check(t, testScenario{
			setupDist: func(distDir string) {
				require.NoError(t, os.WriteFile(filepath.Join(distDir, "file1.tar.gz"), []byte("data"), 0644))
			},
			setupRepo: func(repoDir string) {
				require.NoError(t, os.WriteFile(filepath.Join(repoDir, "install.sh"), []byte("echo install"), 0755))
			},
			wantCount: 2,
		})
	})
}

func TestUnitGhrelease_Publish_DryRun(t *testing.T) {
	t.Parallel()
	type testScenario struct {
		version string
		wantErr bool
		errMsg  string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		tmpDir := t.TempDir()
		distDir := filepath.Join(tmpDir, "target", "dist")
		require.NoError(t, os.MkdirAll(distDir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(distDir, "dummy.tar.gz"), []byte("dummy"), 0644))

		opts := ghrelease.Options{
			RepoDir: tmpDir,
			DistDir: distDir,
			Version: s.version,
			DryRun:  true,
		}

		err := ghrelease.Publish(opts)
		if s.wantErr {
			require.Error(t, err)
			if s.errMsg != "" {
				require.Contains(t, err.Error(), s.errMsg)
			}
			return
		}
		require.NoError(t, err)

		// Verify version.txt was created
		b, err := os.ReadFile(filepath.Join(distDir, "version.txt"))
		require.NoError(t, err)
		expectedVer := s.version
		if !strings.HasPrefix(expectedVer, "v") {
			expectedVer = "v" + expectedVer
		}
		require.Equal(t, expectedVer+"\n", string(b))
	}

	t.Run("Fails if version is empty", func(t *testing.T) {
		check(t, testScenario{
			version: "",
			wantErr: true,
			errMsg:  "version string cannot be empty",
		})
	})

	t.Run("Succeeds on dry run without calling gh and creates version.txt", func(t *testing.T) {
		check(t, testScenario{
			version: "0.1.2",
			wantErr: false,
		})
	})
}

func TestUnitGhrelease_PublishEdge_DryRun(t *testing.T) {
	t.Parallel()
	type testScenario struct {
		version string
		wantErr bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		tmpDir := t.TempDir()
		distDir := filepath.Join(tmpDir, "target", "dist")
		require.NoError(t, os.MkdirAll(distDir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(distDir, "dummy.tar.gz"), []byte("dummy"), 0644))

		opts := ghrelease.Options{
			RepoDir: tmpDir,
			DistDir: distDir,
			Version: s.version,
			DryRun:  true,
		}

		err := ghrelease.PublishEdge(opts)
		if s.wantErr {
			require.Error(t, err)
			return
		}
		require.NoError(t, err)

		// Verify edge version.txt was created
		b, err := os.ReadFile(filepath.Join(distDir, "version.txt"))
		require.NoError(t, err)
		require.Contains(t, string(b), "-edge")
	}

	t.Run("Succeeds on dry run without calling gh and creates edge version.txt", func(t *testing.T) {
		check(t, testScenario{
			version: "v0.1.2",
			wantErr: false,
		})
	})
}

func TestUnitGhrelease_EdgeVersion(t *testing.T) {
	t.Parallel()
	type testScenario struct {
		ver    string
		commit string
		want   string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		got := ghrelease.EdgeVersion(s.ver, s.commit)
		require.Equal(t, s.want, got)
	}

	t.Run("Base version with commit formats edge version", func(t *testing.T) {
		check(t, testScenario{
			ver:    "v0.1.0",
			commit: "abc1234",
			want:   "v0.1.0-edge.abc1234",
		})
	})

	t.Run("Base version without commit formats edge version without dot", func(t *testing.T) {
		check(t, testScenario{
			ver:    "v0.1.0",
			commit: "",
			want:   "v0.1.0-edge",
		})
	})

	t.Run("Version already containing edge is preserved", func(t *testing.T) {
		check(t, testScenario{
			ver:    "v0.1.0-edge.def5678",
			commit: "ignored",
			want:   "v0.1.0-edge.def5678",
		})
	})
}

func TestUnitGhrelease_GetGitCommit(t *testing.T) {
	t.Parallel()
	type testScenario struct {
		setupGit bool
		wantVal  bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		tmpDir := t.TempDir()

		if s.setupGit {
			require.True(t, execz.Cmd("git", "init", "-q").Dir(tmpDir).Run().IsSuccess())
			require.True(t, execz.Cmd("git", "config", "user.name", "Test").Dir(tmpDir).Run().IsSuccess())
			require.True(t, execz.Cmd("git", "config", "user.email", "test@test.local").Dir(tmpDir).Run().IsSuccess())
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "file"), []byte("data"), 0644))
			require.True(t, execz.Cmd("git", "add", "file").Dir(tmpDir).Run().IsSuccess())
			require.True(t, execz.Cmd("git", "commit", "-m", "init").Dir(tmpDir).Run().IsSuccess())
		}

		commit := ghrelease.GetGitCommit(tmpDir)
		if s.wantVal {
			require.NotEmpty(t, commit)
			require.Len(t, commit, 7) // short commit hash
		} else {
			require.Empty(t, commit)
		}
	}

	t.Run("Returns empty string when not in git repo", func(t *testing.T) {
		check(t, testScenario{
			setupGit: false,
			wantVal:  false,
		})
	})

	t.Run("Returns short commit hash when in valid git repo", func(t *testing.T) {
		check(t, testScenario{
			setupGit: true,
			wantVal:  true,
		})
	})
}
