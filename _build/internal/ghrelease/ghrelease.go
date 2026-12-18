package ghrelease

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/infinity6-ai/execllel/execz"
)

// Options holds parameters for publishing releases to GitHub Releases.
type Options struct {
	RepoDir string
	DistDir string
	Version string
	DryRun  bool
}

// CollectAssets gathers all built distribution files for a versioned GitHub Release.
func CollectAssets(distDir, repoDir string) ([]string, error) {
	var assets []string

	// 1. Collect all non-hidden files directly under distDir
	entries, err := os.ReadDir(distDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read dist directory %s: %w", distDir, err)
	}

	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			assets = append(assets, filepath.Join(distDir, e.Name()))
		}
	}

	// 2. Include install.sh if it exists in the repo root
	installScript := filepath.Join(repoDir, "install.sh")
	if _, err := os.Stat(installScript); err == nil {
		assets = append(assets, installScript)
	}

	if len(assets) == 0 {
		return nil, fmt.Errorf("no release assets found in %s", distDir)
	}

	sort.Strings(assets)
	return assets, nil
}

// Publish creates or updates a versioned GitHub Release and uploads distribution assets.
func Publish(opts Options) error {
	if opts.RepoDir == "" {
		opts.RepoDir = "."
	}
	if opts.DistDir == "" {
		opts.DistDir = filepath.Join(opts.RepoDir, "target", "dist")
	}

	ver := opts.Version
	if ver == "" {
		return fmt.Errorf("version string cannot be empty")
	}
	if !strings.HasPrefix(ver, "v") {
		ver = "v" + ver
	}

	// Write version.txt to distDir so it is uploaded as an asset
	if err := os.MkdirAll(opts.DistDir, 0755); err != nil {
		return fmt.Errorf("failed to create dist directory: %w", err)
	}
	if err := os.WriteFile(filepath.Join(opts.DistDir, "version.txt"), []byte(ver+"\n"), 0644); err != nil {
		return fmt.Errorf("failed to write version.txt: %w", err)
	}

	assets, err := CollectAssets(opts.DistDir, opts.RepoDir)
	if err != nil {
		return err
	}

	if opts.DryRun {
		fmt.Printf("==> Dry run: skipping GitHub Release %s creation/upload (%d assets)\n", ver, len(assets))
		return nil
	}

	// Check if release already exists using `gh release view`
	viewRes := execz.Cmd("gh", "release", "view", ver).Dir(opts.RepoDir).Capture().Run()
	if !viewRes.IsSuccess() {
		// Create new release
		args := []string{"release", "create", ver, "--title", ver, "--generate-notes"}
		args = append(args, assets...)
		res := execz.Cmd("gh", args...).Dir(opts.RepoDir).Capture().Run()
		if !res.IsSuccess() {
			return fmt.Errorf("gh release create %s failed: %w (output: %s %s)", ver, res.Err, res.StdoutString(), res.StderrString())
		}
		fmt.Printf("==> Successfully created GitHub Release %s with %d asset(s)\n", ver, len(assets))
		return nil
	}

	// Release already exists: upload assets with --clobber
	uploadArgs := append([]string{"release", "upload", ver, "--clobber"}, assets...)
	res := execz.Cmd("gh", uploadArgs...).Dir(opts.RepoDir).Capture().Run()
	if !res.IsSuccess() {
		return fmt.Errorf("gh release upload %s failed: %w (output: %s %s)", ver, res.Err, res.StdoutString(), res.StderrString())
	}
	fmt.Printf("==> Successfully uploaded %d asset(s) to GitHub Release %s\n", len(assets), ver)
	return nil
}

// GetGitCommit returns the short commit hash for the repository HEAD.
func GetGitCommit(repoDir string) string {
	res := execz.Cmd("git", "rev-parse", "--short", "HEAD").Dir(repoDir).CaptureStdoutOnly().Run()
	if !res.IsSuccess() {
		return ""
	}
	return strings.TrimSpace(res.StdoutString())
}

// EdgeVersion formats an edge version string given a base version and git commit hash.
func EdgeVersion(ver, commit string) string {
	if strings.Contains(ver, "edge") {
		return ver
	}
	if commit != "" && commit != "unknown" {
		return fmt.Sprintf("%s-edge.%s", ver, commit)
	}
	return fmt.Sprintf("%s-edge", ver)
}

// PublishEdge creates or updates the eternal "edge" GitHub Pre-release.
func PublishEdge(opts Options) error {
	if opts.RepoDir == "" {
		opts.RepoDir = "."
	}
	if opts.DistDir == "" {
		opts.DistDir = filepath.Join(opts.RepoDir, "target", "dist")
	}
	if opts.Version == "" {
		return fmt.Errorf("version string cannot be empty")
	}

	commit := GetGitCommit(opts.RepoDir)
	edgeVer := EdgeVersion(opts.Version, commit)

	edgeNotes := "Continuous development build from main"
	if commit != "" {
		edgeNotes = fmt.Sprintf("Continuous development build from main (commit: %s, time: %s)", commit, time.Now().UTC().Format(time.RFC3339))
	}

	// Write edge version.txt to distDir
	if err := os.MkdirAll(opts.DistDir, 0755); err != nil {
		return fmt.Errorf("failed to create dist directory: %w", err)
	}
	if err := os.WriteFile(filepath.Join(opts.DistDir, "version.txt"), []byte(edgeVer+"\n"), 0644); err != nil {
		return fmt.Errorf("failed to write edge version.txt: %w", err)
	}

	assets, err := CollectAssets(opts.DistDir, opts.RepoDir)
	if err != nil {
		return err
	}

	if opts.DryRun {
		fmt.Printf("==> Dry run: skipping GitHub Pre-release edge creation/upload (%d assets)\n", len(assets))
		return nil
	}

	viewRes := execz.Cmd("gh", "release", "view", "edge").Dir(opts.RepoDir).Capture().Run()
	if !viewRes.IsSuccess() {
		args := []string{"release", "create", "edge", "--title", "edge", "--notes", edgeNotes, "--prerelease", "--target", "main"}
		args = append(args, assets...)
		res := execz.Cmd("gh", args...).Dir(opts.RepoDir).Capture().Run()
		if !res.IsSuccess() {
			return fmt.Errorf("gh release create edge failed: %w (output: %s %s)", res.Err, res.StdoutString(), res.StderrString())
		}
		fmt.Printf("==> Successfully created GitHub Pre-release edge with %d asset(s)\n", len(assets))
		return nil
	}

	// Update existing edge release
	editRes := execz.Cmd("gh", "release", "edit", "edge", "--notes", edgeNotes).Dir(opts.RepoDir).Capture().Run()
	if !editRes.IsSuccess() {
		return fmt.Errorf("gh release edit edge failed: %w (output: %s %s)", editRes.Err, editRes.StdoutString(), editRes.StderrString())
	}

	uploadArgs := append([]string{"release", "upload", "edge", "--clobber"}, assets...)
	res := execz.Cmd("gh", uploadArgs...).Dir(opts.RepoDir).Capture().Run()
	if !res.IsSuccess() {
		return fmt.Errorf("gh release upload edge failed: %w (output: %s %s)", res.Err, res.StdoutString(), res.StderrString())
	}
	fmt.Printf("==> Successfully uploaded %d asset(s) to GitHub Pre-release edge\n", len(assets))
	return nil
}

// Drop deletes a GitHub Release and its assets.
func Drop(repoDir, version string) error {
	if repoDir == "" {
		repoDir = "."
	}
	if version == "" {
		return fmt.Errorf("version string cannot be empty")
	}

	viewRes := execz.Cmd("gh", "release", "view", version).Dir(repoDir).Capture().Run()
	if viewRes.IsSuccess() {
		delRes := execz.Cmd("gh", "release", "delete", version, "--yes").Dir(repoDir).Capture().Run()
		if !delRes.IsSuccess() {
			return fmt.Errorf("failed deleting GitHub Release %s: %w (output: %s %s)", version, delRes.Err, delRes.StdoutString(), delRes.StderrString())
		}
		fmt.Printf("==> Successfully deleted GitHub Release %s\n", version)
	}
	return nil
}
