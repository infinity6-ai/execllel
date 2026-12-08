package dist

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Build creates .tar.gz archives, .base64.txt representations, and .sha256.txt checksums
// for all executable binaries located in binDir, saving the output artifacts into distDir.
// It returns the list of packaged binary names.
func Build(binDir, distDir string) ([]string, error) {
	entries, err := os.ReadDir(binDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read binary directory %s: %w", binDir, err)
	}

	if err := os.MkdirAll(distDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create distribution directory %s: %w", distDir, err)
	}

	var binaries []string
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		binaries = append(binaries, entry.Name())
	}

	if len(binaries) == 0 {
		return nil, fmt.Errorf("no binaries found in %s to package", binDir)
	}

	sort.Strings(binaries)

	for _, binName := range binaries {
		binPath := filepath.Join(binDir, binName)
		tarGzName := binName + ".tar.gz"
		tarGzPath := filepath.Join(distDir, tarGzName)

		// 1. Create .tar.gz
		if err := CreateTarGz(binPath, tarGzPath); err != nil {
			return nil, fmt.Errorf("failed to package archive for %s: %w", binName, err)
		}

		// 2. Create .tar.gz.base64.txt
		base64Path := tarGzPath + ".base64.txt"
		if err := CreateBase64(tarGzPath, base64Path); err != nil {
			return nil, fmt.Errorf("failed to encode base64 for %s: %w", tarGzName, err)
		}

		// 3. Create .sha256.txt checksum for .tar.gz
		if err := WriteSha256File(tarGzPath); err != nil {
			return nil, fmt.Errorf("failed to write sha256 checksum for %s: %w", tarGzName, err)
		}

		// 4. Create .sha256.txt checksum for .tar.gz.base64.txt
		if err := WriteSha256File(base64Path); err != nil {
			return nil, fmt.Errorf("failed to write sha256 checksum for %s: %w", filepath.Base(base64Path), err)
		}
	}

	return binaries, nil
}

// CreateTarGz packages a single binary into a .tar.gz archive.
// The executable inside the archive is normalized to "execllel" (or "execllel.exe" for Windows).
func CreateTarGz(srcPath, destTarGzPath string) error {
	srcFile, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("failed to open source binary %s: %w", srcPath, err)
	}
	defer srcFile.Close()

	info, err := srcFile.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat source binary %s: %w", srcPath, err)
	}

	tarGzFile, err := os.Create(destTarGzPath)
	if err != nil {
		return fmt.Errorf("failed to create archive destination %s: %w", destTarGzPath, err)
	}
	defer tarGzFile.Close()

	gw := gzip.NewWriter(tarGzFile)
	defer gw.Close()

	tw := tar.NewWriter(gw)
	defer tw.Close()

	baseName := filepath.Base(srcPath)
	entryName := "execllel"
	if strings.HasSuffix(baseName, ".exe") {
		entryName = "execllel.exe"
	}

	hdr := &tar.Header{
		Name:    entryName,
		Mode:    0755,
		Size:    info.Size(),
		ModTime: info.ModTime(),
	}

	if err := tw.WriteHeader(hdr); err != nil {
		return fmt.Errorf("failed to write tar header for %s: %w", entryName, err)
	}

	if _, err := io.Copy(tw, srcFile); err != nil {
		return fmt.Errorf("failed to write tar content for %s: %w", entryName, err)
	}

	if err := tw.Close(); err != nil {
		return fmt.Errorf("failed to close tar writer for %s: %w", destTarGzPath, err)
	}
	if err := gw.Close(); err != nil {
		return fmt.Errorf("failed to close gzip writer for %s: %w", destTarGzPath, err)
	}

	return nil
}

// CreateBase64 reads srcPath and writes its base64-encoded string followed by a newline to destBase64Path.
func CreateBase64(srcPath, destBase64Path string) error {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("failed to read source file %s: %w", srcPath, err)
	}

	encoded := base64.StdEncoding.EncodeToString(data)
	if err := os.WriteFile(destBase64Path, []byte(encoded+"\n"), 0644); err != nil {
		return fmt.Errorf("failed to write base64 destination %s: %w", destBase64Path, err)
	}
	return nil
}

// WriteSha256File computes the SHA-256 hash of filePath and writes a companion "<filePath>.sha256.txt"
// using standard sha256sum format ("<hash>  <filename>\n").
func WriteSha256File(filePath string) error {
	hash, err := Sha256File(filePath)
	if err != nil {
		return err
	}

	content := fmt.Sprintf("%s  %s\n", hash, filepath.Base(filePath))
	shaPath := filePath + ".sha256.txt"
	if err := os.WriteFile(shaPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("failed to write sha256 file %s: %w", shaPath, err)
	}
	return nil
}

// Sha256File returns the lowercase hex-encoded SHA-256 checksum of the specified file.
func Sha256File(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open file %s: %w", filePath, err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("failed to compute hash for %s: %w", filePath, err)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
