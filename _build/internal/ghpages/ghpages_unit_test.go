package ghpages_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/infinity6-ai/execllel/_build/internal/ghpages"
	"github.com/stretchr/testify/require"
)

func TestUnitGhpages_FormatFileSize(t *testing.T) {
	type testScenario struct {
		bytes int64
		want  string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		got := ghpages.FormatFileSize(s.bytes)
		require.Equal(t, s.want, got)
	}

	t.Run("Zero bytes", func(t *testing.T) {
		check(t, testScenario{bytes: 0, want: "0 B"})
	})

	t.Run("Bytes under 1KB", func(t *testing.T) {
		check(t, testScenario{bytes: 512, want: "512 B"})
	})

	t.Run("Kilobytes", func(t *testing.T) {
		check(t, testScenario{bytes: 1536, want: "1.5 K"})
	})

	t.Run("Megabytes", func(t *testing.T) {
		check(t, testScenario{bytes: 2097152, want: "2.0 M"})
	})
}

func TestUnitGhpages_HTMLTemplates(t *testing.T) {
	t.Run("Channel index contains files and channel name", func(t *testing.T) {
		files := []ghpages.FileItem{
			{Name: "execllel-linux-amd64.tar.gz", Size: "2.5 M"},
			{Name: "execllel-darwin-arm64.tar.gz", Size: "2.4 M"},
		}
		html := ghpages.GenerateChannelIndex("edge", "2026-12-08T00:00:00Z", files)
		require.Contains(t, html, "execllel releases: edge")
		require.Contains(t, html, "execllel-linux-amd64.tar.gz")
		require.Contains(t, html, "2.5 M")
		require.Contains(t, html, "execllel-darwin-arm64.tar.gz")
		require.Contains(t, html, "2.4 M")
	})

	t.Run("Root index contains install script and channel links", func(t *testing.T) {
		html := ghpages.GenerateRootIndex()
		require.Contains(t, html, "curl -sSL https://infinity6-ai.github.io/execllel/install.sh | bash")
		require.Contains(t, html, "release/latest/")
		require.Contains(t, html, "release/edge/")
	})
}

func TestUnitGhpages_PrepareChannel(t *testing.T) {
	workDir := t.TempDir()
	distDir := t.TempDir()

	// create dummy artifact in dist
	dummyArtifact := filepath.Join(distDir, "execllel-linux-amd64.tar.gz")
	require.NoError(t, os.WriteFile(dummyArtifact, []byte("binary data"), 0o644))

	ghpages.PrepareChannel(workDir, distDir, "edge", "v1.2.3")

	channelDir := filepath.Join(workDir, "release", "edge")
	require.DirExists(t, channelDir)

	// verify copied artifact
	copiedArtifact := filepath.Join(channelDir, "execllel-linux-amd64.tar.gz")
	require.FileExists(t, copiedArtifact)

	// verify version.txt
	versionFile := filepath.Join(channelDir, "version.txt")
	require.FileExists(t, versionFile)
	data, err := os.ReadFile(versionFile)
	require.NoError(t, err)
	require.Equal(t, "v1.2.3\n", string(data))

	// verify index.html
	indexFile := filepath.Join(channelDir, "index.html")
	require.FileExists(t, indexFile)
	indexData, err := os.ReadFile(indexFile)
	require.NoError(t, err)
	require.Contains(t, string(indexData), "execllel-linux-amd64.tar.gz")
}

func TestUnitGhpages_Publish(t *testing.T) {
	t.Run("Missing dist directory fails", func(t *testing.T) {
		err := ghpages.Publish(ghpages.Options{
			DistDir: "/non/existent/path",
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "missing or empty")
	})

	t.Run("Dry-run publish succeeds with local git repo", func(t *testing.T) {
		// create a local git repo to act as remote origin
		remoteDir := t.TempDir()
		cmd := exec.Command("git", "init", "--bare")
		cmd.Dir = remoteDir
		require.NoError(t, cmd.Run())

		// create root repo
		rootDir := t.TempDir()
		cmd = exec.Command("git", "init")
		cmd.Dir = rootDir
		require.NoError(t, cmd.Run())

		cmd = exec.Command("git", "config", "user.name", "test-user")
		cmd.Dir = rootDir
		require.NoError(t, cmd.Run())

		cmd = exec.Command("git", "config", "user.email", "test@test.local")
		cmd.Dir = rootDir
		require.NoError(t, cmd.Run())

		cmd = exec.Command("git", "remote", "add", "origin", remoteDir)
		cmd.Dir = rootDir
		require.NoError(t, cmd.Run())

		// create dist artifacts
		distDir := filepath.Join(rootDir, "target", "dist")
		require.NoError(t, os.MkdirAll(distDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(distDir, "execllel-linux-amd64.tar.gz"), []byte("payload"), 0o644))

		// run Publish in DryRun mode
		err := ghpages.Publish(ghpages.Options{
			RootDir:   rootDir,
			DistDir:   distDir,
			RemoteURL: remoteDir,
			Version:   "v0.1.0",
			Channels:  []string{"edge"},
			DryRun:    true,
		})
		require.NoError(t, err)
	})
}
