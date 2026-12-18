//go:build !testcover

package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/infinity6-ai/execllel/version"
	"github.com/spf13/cobra"
)

// DefaultBaseURL is the official distribution URL hosted on GitHub Releases.
const DefaultBaseURL = "https://github.com/infinity6-ai/execllel/releases"

// GetBaseURL returns the update base URL, checking EXECLLEL_UPDATE_URL environment override first.
func GetBaseURL() string {
	if env := os.Getenv("EXECLLEL_UPDATE_URL"); env != "" {
		return strings.TrimRight(env, "/")
	}
	return DefaultBaseURL
}

// ResolveAssetURL resolves the download URL for a given release channel or version and filename.
func ResolveAssetURL(baseURL, channel, filename string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	if strings.Contains(baseURL, "github.com") && strings.HasSuffix(baseURL, "/releases") {
		if channel == "latest" || channel == "" {
			return fmt.Sprintf("%s/latest/download/%s", baseURL, filename)
		}
		if channel == "edge" {
			return fmt.Sprintf("%s/download/edge/%s", baseURL, filename)
		}
		tag := channel
		if !strings.HasPrefix(strings.ToLower(tag), "v") {
			tag = "v" + tag
		}
		return fmt.Sprintf("%s/download/%s/%s", baseURL, tag, filename)
	}
	return fmt.Sprintf("%s/release/%s/%s", baseURL, channel, filename)
}

// Prepare registers the update command tree under the given parent command.
func Prepare(ctx context.Context, parentCmd *cobra.Command) {
	parentCmd.AddCommand(NewCommand(ctx))
}

// NewCommand creates and returns the root update command with check and do subcommands.
func NewCommand(ctx context.Context) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Check for or apply updates to execllel",
	}

	cmd.AddCommand(NewCheckCommand(ctx))
	cmd.AddCommand(NewDoCommand(ctx))
	return cmd
}

// NewCheckCommand creates the update check subcommand.
func NewCheckCommand(ctx context.Context) *cobra.Command {
	var edge bool

	cmd := &cobra.Command{
		Use:           "check",
		Short:         "Check for newer versions of execllel",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			channel := "latest"
			if edge {
				channel = "edge"
			}
			baseURL := GetBaseURL()
			currentVer := version.Version()

			remoteVer, err := FetchRemoteVersion(ctx, nil, baseURL, channel)
			if err != nil {
				return err
			}

			if channel == "edge" {
				if remoteVer == currentVer {
					fmt.Fprintf(cmd.OutOrStdout(), "execllel is up to date (edge version: %s)\n", currentVer)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "edge channel available (current: %s, remote: %s)\n", currentVer, remoteVer)
					fmt.Fprintf(cmd.OutOrStdout(), "Run 'execllel update do --edge' to install edge build.\n")
				}
				return nil
			}

			if remoteVer == currentVer {
				fmt.Fprintf(cmd.OutOrStdout(), "execllel is up to date (version: %s)\n", currentVer)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "update available: %s -> %s\n", currentVer, remoteVer)
				fmt.Fprintf(cmd.OutOrStdout(), "Run 'execllel update do' to update.\n")
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&edge, "edge", false, "Check the edge channel instead of latest")
	return cmd
}

// NewDoCommand creates the update do subcommand.
func NewDoCommand(ctx context.Context) *cobra.Command {
	var edge bool
	var force bool

	cmd := &cobra.Command{
		Use:           "do",
		Short:         "Download and apply self-update to the current binary",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			channel := "latest"
			if edge {
				channel = "edge"
			}
			baseURL := GetBaseURL()
			currentVer := version.Version()

			if !force {
				remoteVer, err := FetchRemoteVersion(ctx, nil, baseURL, channel)
				if err == nil && remoteVer == currentVer {
					fmt.Fprintf(cmd.OutOrStdout(), "execllel is already up to date (%s)\n", currentVer)
					return nil
				}
			}

			fmt.Fprintf(cmd.OutOrStdout(), "==> Fetching %s update for %s/%s...\n", channel, runtime.GOOS, runtime.GOARCH)
			newBinary, err := DownloadAndExtractBinary(ctx, nil, baseURL, channel, runtime.GOOS, runtime.GOARCH)
			if err != nil {
				return err
			}

			execPath, err := os.Executable()
			if err != nil {
				return fmt.Errorf("failed to locate current executable path: %w", err)
			}

			if err := ApplyUpdate(execPath, newBinary); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "==> Successfully updated execllel (%s channel) at %s\n", channel, execPath)
			return nil
		},
	}

	cmd.Flags().BoolVar(&edge, "edge", false, "Update to the edge channel (always updates without checking)")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Force update even if already on the latest version")
	return cmd
}

// FetchRemoteVersion retrieves the version string from <baseURL>/release/<channel>/version.txt.
func FetchRemoteVersion(ctx context.Context, client *http.Client, baseURL, channel string) (string, error) {
	if client == nil {
		client = http.DefaultClient
	}

	url := ResolveAssetURL(baseURL, channel, "version.txt")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("failed to build version request for %s: %w", url, err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch version from %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch version from %s (HTTP status: %d)", url, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read version response from %s: %w", url, err)
	}

	ver := strings.TrimSpace(string(body))
	if ver == "" {
		return "", fmt.Errorf("empty version string returned from %s", url)
	}
	return ver, nil
}

// DownloadAndExtractBinary downloads the base64-encoded tar.gz payload from the release channel
// and extracts the target executable directly in memory.
func DownloadAndExtractBinary(ctx context.Context, client *http.Client, baseURL, channel, goos, goarch string) ([]byte, error) {
	if client == nil {
		client = http.DefaultClient
	}

	binName := fmt.Sprintf("execllel-%s-%s", goos, goarch)
	if goos == "windows" {
		binName += ".exe"
	}
	base64FileName := binName + ".tar.gz.base64.txt"
	url := ResolveAssetURL(baseURL, channel, base64FileName)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to build download request for %s: %w", url, err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to download release payload from %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to download payload from %s (HTTP status: %d)", url, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read payload from %s: %w", url, err)
	}

	cleaned := strings.TrimSpace(string(body))
	tarGzBytes, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return nil, fmt.Errorf("failed to decode base64 release payload from %s: %w", url, err)
	}

	return ExtractBinaryFromTarGz(tarGzBytes, goos)
}

// ExtractBinaryFromTarGz parses an in-memory .tar.gz archive and extracts the binary contents.
func ExtractBinaryFromTarGz(tarGzBytes []byte, goos string) ([]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(tarGzBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create gzip reader: %w", err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	targetName := "execllel"
	if goos == "windows" {
		targetName = "execllel.exe"
	}

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed reading tar stream: %w", err)
		}

		base := filepath.Base(hdr.Name)
		if base == targetName || hdr.Name == targetName || strings.HasPrefix(base, "execllel") {
			binData, err := io.ReadAll(tr)
			if err != nil {
				return nil, fmt.Errorf("failed reading binary data from tar archive: %w", err)
			}
			return binData, nil
		}
	}

	return nil, fmt.Errorf("binary executable %q not found in release archive", targetName)
}

// ApplyUpdate writes the new binary over targetPath atomically.
func ApplyUpdate(targetPath string, newBinary []byte) error {
	realPath, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		realPath = targetPath
	}

	dir := filepath.Dir(realPath)

	targetPerm := os.ModePerm
	if info, err := os.Stat(realPath); err == nil {
		targetPerm = info.Mode().Perm()
	}

	// Windows locks running executables against write, but allows rename
	if runtime.GOOS == "windows" {
		oldPath := realPath + ".old"
		if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("failed to clean old binary %s: %w", oldPath, err)
		}
		if err := os.Rename(realPath, oldPath); err != nil {
			return fmt.Errorf("failed to rename existing binary on Windows: %w", err)
		}
		if err := os.WriteFile(realPath, newBinary, targetPerm); err != nil {
			if restoreErr := os.Rename(oldPath, realPath); restoreErr != nil {
				return fmt.Errorf("failed to write updated binary (%w) and failed to restore original binary: %v", err, restoreErr)
			}
			return fmt.Errorf("failed to write updated binary: %w", err)
		}
		if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("failed to remove old binary: %w", err)
		}
		return nil
	}

	// Unix atomic replacement: write temp file in same directory, chmod with target permissions, and atomic os.Rename
	tmpFile, err := os.CreateTemp(dir, "execllel-update-*")
	if err != nil {
		return fmt.Errorf("failed to create temp file in %s (check write permissions): %w", dir, err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = os.Remove(tmpPath)
	}()
	defer func() {
		_ = tmpFile.Close()
	}()

	if _, err := tmpFile.Write(newBinary); err != nil {
		return fmt.Errorf("failed to write new binary to temp file: %w", err)
	}
	if err := tmpFile.Chmod(targetPerm); err != nil {
		return fmt.Errorf("failed to set executable permissions: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to flush temp binary: %w", err)
	}

	if err := os.Rename(tmpPath, realPath); err != nil {
		return fmt.Errorf("failed to replace binary at %s: %w", realPath, err)
	}

	return nil
}
