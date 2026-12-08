package dist_test

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infinity6-ai/execllel/_buildllel/internal/dist"
	"github.com/stretchr/testify/require"
)

func TestUnitBuild(t *testing.T) {
	type testScenario struct {
		name          string
		setupFiles    map[string]string
		wantErr       bool
		errContains   string
		validateFiles []string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		tmpDir := t.TempDir()
		binDir := filepath.Join(tmpDir, "bin")
		distDir := filepath.Join(tmpDir, "dist")

		if s.setupFiles != nil {
			require.NoError(t, os.MkdirAll(binDir, 0755))
			for fname, content := range s.setupFiles {
				require.NoError(t, os.WriteFile(filepath.Join(binDir, fname), []byte(content), 0755))
			}
		}

		_, err := dist.Build(binDir, distDir)
		if s.wantErr {
			require.Error(t, err)
			if s.errContains != "" {
				require.Contains(t, err.Error(), s.errContains)
			}
			return
		}
		require.NoError(t, err)

		for _, expectedRel := range s.validateFiles {
			fullPath := filepath.Join(distDir, expectedRel)
			require.FileExists(t, fullPath)
		}
	}

	t.Run("Non-existent bin directory returns error", func(t *testing.T) {
		check(t, testScenario{
			name:        "missing bin dir",
			setupFiles:  nil,
			wantErr:     true,
			errContains: "failed to read binary directory",
		})
	})

	t.Run("Empty bin directory returns error", func(t *testing.T) {
		check(t, testScenario{
			name:        "empty bin dir",
			setupFiles:  map[string]string{},
			wantErr:     true,
			errContains: "no binaries found",
		})
	})

	t.Run("Packages unix and windows binaries with tar.gz, base64 and sha256 files", func(t *testing.T) {
		check(t, testScenario{
			name: "unix and windows binaries",
			setupFiles: map[string]string{
				"execllel-linux-amd64":          "ELF dummy binary",
				"execllel-windows-amd64.exe":    "MZ dummy binary",
			},
			wantErr: false,
			validateFiles: []string{
				"execllel-linux-amd64.tar.gz",
				"execllel-linux-amd64.tar.gz.base64.txt",
				"execllel-linux-amd64.tar.gz.sha256.txt",
				"execllel-linux-amd64.tar.gz.base64.txt.sha256.txt",
				"execllel-windows-amd64.exe.tar.gz",
				"execllel-windows-amd64.exe.tar.gz.base64.txt",
				"execllel-windows-amd64.exe.tar.gz.sha256.txt",
				"execllel-windows-amd64.exe.tar.gz.base64.txt.sha256.txt",
			},
		})
	})
}

func TestUnitTarGzContentAndIntegrity(t *testing.T) {
	tmpDir := t.TempDir()
	binDir := filepath.Join(tmpDir, "bin")
	distDir := filepath.Join(tmpDir, "dist")
	require.NoError(t, os.MkdirAll(binDir, 0755))

	binaryPayload := "executable binary test payload 1234567890"
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "execllel-linux-amd64"), []byte(binaryPayload), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "execllel-windows-amd64.exe"), []byte(binaryPayload), 0755))

	binaries, err := dist.Build(binDir, distDir)
	require.NoError(t, err)
	require.Equal(t, []string{"execllel-linux-amd64", "execllel-windows-amd64.exe"}, binaries)

	t.Run("Linux tar.gz contains normalized execllel entry with executable mode", func(t *testing.T) {
		tarPath := filepath.Join(distDir, "execllel-linux-amd64.tar.gz")
		f, err := os.Open(tarPath)
		require.NoError(t, err)
		defer f.Close()

		gr, err := gzip.NewReader(f)
		require.NoError(t, err)
		defer gr.Close()

		tr := tar.NewReader(gr)
		hdr, err := tr.Next()
		require.NoError(t, err)
		require.Equal(t, "execllel", hdr.Name)
		require.Equal(t, int64(0755), hdr.Mode)

		content, err := io.ReadAll(tr)
		require.NoError(t, err)
		require.Equal(t, binaryPayload, string(content))
	})

	t.Run("Windows tar.gz contains normalized execllel.exe entry", func(t *testing.T) {
		tarPath := filepath.Join(distDir, "execllel-windows-amd64.exe.tar.gz")
		f, err := os.Open(tarPath)
		require.NoError(t, err)
		defer f.Close()

		gr, err := gzip.NewReader(f)
		require.NoError(t, err)
		defer gr.Close()

		tr := tar.NewReader(gr)
		hdr, err := tr.Next()
		require.NoError(t, err)
		require.Equal(t, "execllel.exe", hdr.Name)

		content, err := io.ReadAll(tr)
		require.NoError(t, err)
		require.Equal(t, binaryPayload, string(content))
	})

	t.Run("Base64 text decodes back to identical tar.gz file", func(t *testing.T) {
		tarPath := filepath.Join(distDir, "execllel-linux-amd64.tar.gz")
		originalBytes, err := os.ReadFile(tarPath)
		require.NoError(t, err)

		b64Path := filepath.Join(distDir, "execllel-linux-amd64.tar.gz.base64.txt")
		b64Content, err := os.ReadFile(b64Path)
		require.NoError(t, err)

		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b64Content)))
		require.NoError(t, err)
		require.Equal(t, originalBytes, decoded)
	})

	t.Run("Sha256 files contain valid hash and match original files", func(t *testing.T) {
		tarPath := filepath.Join(distDir, "execllel-linux-amd64.tar.gz")
		tarBytes, err := os.ReadFile(tarPath)
		require.NoError(t, err)
		expectedTarHash := fmt.Sprintf("%x", sha256.Sum256(tarBytes))

		shaPath := filepath.Join(distDir, "execllel-linux-amd64.tar.gz.sha256.txt")
		shaContent, err := os.ReadFile(shaPath)
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("%s  execllel-linux-amd64.tar.gz\n", expectedTarHash), string(shaContent))

		b64Path := filepath.Join(distDir, "execllel-linux-amd64.tar.gz.base64.txt")
		b64Bytes, err := os.ReadFile(b64Path)
		require.NoError(t, err)
		expectedB64Hash := fmt.Sprintf("%x", sha256.Sum256(b64Bytes))

		b64ShaPath := filepath.Join(distDir, "execllel-linux-amd64.tar.gz.base64.txt.sha256.txt")
		b64ShaContent, err := os.ReadFile(b64ShaPath)
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("%s  execllel-linux-amd64.tar.gz.base64.txt\n", expectedB64Hash), string(b64ShaContent))
	})
}
