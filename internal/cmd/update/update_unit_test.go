package update_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/infinity6-ai/execllel/internal/cmd/update"
	"github.com/infinity6-ai/execllel/version"
	"github.com/stretchr/testify/require"
)

func createTestTarGzBase64(t *testing.T, entryName, content string) string {
	t.Helper()

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	hdr := &tar.Header{
		Name: entryName,
		Mode: 0755,
		Size: int64(len(content)),
	}
	require.NoError(t, tw.WriteHeader(hdr))
	_, err := tw.Write([]byte(content))
	require.NoError(t, err)

	require.NoError(t, tw.Close())
	require.NoError(t, gw.Close())

	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestUnitFetchRemoteVersion(t *testing.T) {
	ctx := context.Background()

	t.Run("Fetches remote version successfully", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, "/release/latest/version.txt", r.URL.Path)
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte("v0.0.5\n"))
			require.NoError(t, err)
		}))
		defer server.Close()

		ver, err := update.FetchRemoteVersion(ctx, server.Client(), server.URL, "latest")
		require.NoError(t, err)
		require.Equal(t, "v0.0.5", ver)
	})

	t.Run("Returns error on HTTP 404", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()

		_, err := update.FetchRemoteVersion(ctx, server.Client(), server.URL, "latest")
		require.Error(t, err)
		require.Contains(t, err.Error(), "status: 404")
	})

	t.Run("Returns error on empty response body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte("   \n"))
			require.NoError(t, err)
		}))
		defer server.Close()

		_, err := update.FetchRemoteVersion(ctx, server.Client(), server.URL, "latest")
		require.Error(t, err)
		require.Contains(t, err.Error(), "empty version string")
	})
}

func TestUnitExtractBinaryFromTarGz(t *testing.T) {
	t.Run("Extracts unix binary accurately", func(t *testing.T) {
		payload := "mock-binary-payload-unix"
		b64 := createTestTarGzBase64(t, "execllel", payload)
		tarGzBytes, err := base64.StdEncoding.DecodeString(b64)
		require.NoError(t, err)

		extracted, err := update.ExtractBinaryFromTarGz(tarGzBytes, "linux")
		require.NoError(t, err)
		require.Equal(t, payload, string(extracted))
	})

	t.Run("Extracts windows binary with .exe extension", func(t *testing.T) {
		payload := "mock-binary-payload-windows"
		b64 := createTestTarGzBase64(t, "execllel.exe", payload)
		tarGzBytes, err := base64.StdEncoding.DecodeString(b64)
		require.NoError(t, err)

		extracted, err := update.ExtractBinaryFromTarGz(tarGzBytes, "windows")
		require.NoError(t, err)
		require.Equal(t, payload, string(extracted))
	})

	t.Run("Returns error when binary is missing in tar archive", func(t *testing.T) {
		b64 := createTestTarGzBase64(t, "unrelated-file.txt", "some-text")
		tarGzBytes, err := base64.StdEncoding.DecodeString(b64)
		require.NoError(t, err)

		_, err = update.ExtractBinaryFromTarGz(tarGzBytes, "linux")
		require.Error(t, err)
		require.Contains(t, err.Error(), "not found in release archive")
	})

	t.Run("Returns error on corrupted gzip bytes", func(t *testing.T) {
		_, err := update.ExtractBinaryFromTarGz([]byte("not-gzip-data"), "linux")
		require.Error(t, err)
		require.Contains(t, err.Error(), "failed to create gzip reader")
	})
}

func TestUnitDownloadAndExtractBinary(t *testing.T) {
	ctx := context.Background()
	payload := "test-download-binary-payload"
	goos := runtime.GOOS
	goarch := runtime.GOARCH

	binName := fmt.Sprintf("execllel-%s-%s", goos, goarch)
	if goos == "windows" {
		binName += ".exe"
	}
	expectedFile := binName + ".tar.gz.base64.txt"
	entryName := "execllel"
	if goos == "windows" {
		entryName = "execllel.exe"
	}
	b64Payload := createTestTarGzBase64(t, entryName, payload)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/release/edge/"+expectedFile {
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte(b64Payload + "\n"))
			require.NoError(t, err)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	t.Run("Downloads and extracts binary from edge channel", func(t *testing.T) {
		extracted, err := update.DownloadAndExtractBinary(ctx, server.Client(), server.URL, "edge", goos, goarch)
		require.NoError(t, err)
		require.Equal(t, payload, string(extracted))
	})

	t.Run("Returns error when file not found on server", func(t *testing.T) {
		_, err := update.DownloadAndExtractBinary(ctx, server.Client(), server.URL, "nonexistent", goos, goarch)
		require.Error(t, err)
		require.Contains(t, err.Error(), "HTTP status: 404")
	})
}

func TestUnitApplyUpdate(t *testing.T) {
	t.Run("Replaces target binary atomically with executable permissions", func(t *testing.T) {
		tmpDir := t.TempDir()
		targetBinary := filepath.Join(tmpDir, "execllel")

		initialContent := "original-binary-v0"
		require.NoError(t, os.WriteFile(targetBinary, []byte(initialContent), 0755))

		newContent := []byte("new-updated-binary-v1")
		require.NoError(t, update.ApplyUpdate(targetBinary, newContent))

		readBytes, err := os.ReadFile(targetBinary)
		require.NoError(t, err)
		require.Equal(t, newContent, readBytes)

		info, err := os.Stat(targetBinary)
		require.NoError(t, err)
		// Mode executable bit check (on non-windows systems)
		if runtime.GOOS != "windows" {
			require.True(t, info.Mode()&0111 != 0, "expected executable permissions")
		}
	})

	t.Run("Follows symlinks and updates the real file destination", func(t *testing.T) {
		tmpDir := t.TempDir()
		realBinary := filepath.Join(tmpDir, "execllel-real")
		symlinkBinary := filepath.Join(tmpDir, "execllel-symlink")

		require.NoError(t, os.WriteFile(realBinary, []byte("v0"), 0755))
		require.NoError(t, os.Symlink(realBinary, symlinkBinary))

		newContent := []byte("v1-updated")
		require.NoError(t, update.ApplyUpdate(symlinkBinary, newContent))

		readReal, err := os.ReadFile(realBinary)
		require.NoError(t, err)
		require.Equal(t, newContent, readReal)
	})

	t.Run("Preserves custom permissions of existing binary", func(t *testing.T) {
		tmpDir := t.TempDir()
		targetBinary := filepath.Join(tmpDir, "execllel-custom")

		require.NoError(t, os.WriteFile(targetBinary, []byte("v0"), 0700))

		newContent := []byte("v1-updated")
		require.NoError(t, update.ApplyUpdate(targetBinary, newContent))

		readBytes, err := os.ReadFile(targetBinary)
		require.NoError(t, err)
		require.Equal(t, newContent, readBytes)

		info, err := os.Stat(targetBinary)
		require.NoError(t, err)
		if runtime.GOOS != "windows" {
			require.Equal(t, os.FileMode(0700), info.Mode().Perm())
		}
	})
}

func TestUnitUpdateCommand_CLI(t *testing.T) {
	ctx := context.Background()

	t.Run("NewCommand registers check and do subcommands", func(t *testing.T) {
		cmd := update.NewCommand(ctx)
		require.NotNil(t, cmd)
		require.Equal(t, "update", cmd.Use)

		checkCmd, _, err := cmd.Find([]string{"check"})
		require.NoError(t, err)
		require.Equal(t, "check", checkCmd.Name())

		doCmd, _, err := cmd.Find([]string{"do"})
		require.NoError(t, err)
		require.Equal(t, "do", doCmd.Name())
	})

	t.Run("Check command reports when up to date", func(t *testing.T) {
		currentVer := version.Version()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte(currentVer + "\n"))
			require.NoError(t, err)
		}))
		defer server.Close()

		t.Setenv("EXECLLEL_UPDATE_URL", server.URL)

		cmd := update.NewCheckCommand(ctx)
		var out bytes.Buffer
		cmd.SetOut(&out)

		require.NoError(t, cmd.Execute())
		require.Contains(t, out.String(), "execllel is up to date")
	})

	t.Run("Check command reports when update is available", func(t *testing.T) {
		currentVer := version.Version()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte("v9.9.9\n"))
			require.NoError(t, err)
		}))
		defer server.Close()

		t.Setenv("EXECLLEL_UPDATE_URL", server.URL)

		cmd := update.NewCheckCommand(ctx)
		var out bytes.Buffer
		cmd.SetOut(&out)

		require.NoError(t, cmd.Execute())
		require.Contains(t, out.String(), fmt.Sprintf("update available: %s -> v9.9.9", currentVer))
		require.Contains(t, out.String(), "execllel update do")
	})

	t.Run("Check command with --edge flag queries edge channel", func(t *testing.T) {
		var requestedPath string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestedPath = r.URL.Path
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte("v9.9.9-edge\n"))
			require.NoError(t, err)
		}))
		defer server.Close()

		t.Setenv("EXECLLEL_UPDATE_URL", server.URL)

		cmd := update.NewCheckCommand(ctx)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"--edge"})

		require.NoError(t, cmd.Execute())
		require.Equal(t, "/release/edge/version.txt", requestedPath)
		require.Contains(t, out.String(), "edge channel available")
	})

	t.Run("Do command already up to date exits cleanly without downloading", func(t *testing.T) {
		currentVer := version.Version()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte(currentVer + "\n"))
			require.NoError(t, err)
		}))
		defer server.Close()

		t.Setenv("EXECLLEL_UPDATE_URL", server.URL)

		cmd := update.NewDoCommand(ctx)
		var out bytes.Buffer
		cmd.SetOut(&out)

		require.NoError(t, cmd.Execute())
		require.Contains(t, out.String(), "already up to date")
	})
}
