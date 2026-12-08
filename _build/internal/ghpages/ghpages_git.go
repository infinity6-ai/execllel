package ghpages

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/infinity6-ai/execllel/internal/executil"
	"github.com/infinity6-ai/execllel/must"
)

func publishGit(opts Options, tmpDir string) {
	remoteURL := opts.RemoteURL
	if remoteURL == "" {
		res := executil.Cmd("git", "config", "--get", "remote.origin.url").Capture().Run()
		remoteURL = res.StdoutString()
	}
	if remoteURL == "" {
		must.Must(fmt.Errorf("no git remote.origin.url configured in repository"))
	}

	userName := executil.Cmd("git", "-C", opts.RootDir, "config", "user.name").Capture().Run().StdoutString()
	if userName == "" {
		userName = "execllel-release"
	}
	userEmail := executil.Cmd("git", "-C", opts.RootDir, "config", "user.email").Capture().Run().StdoutString()
	if userEmail == "" {
		userEmail = "release@execllel.local"
	}

	git := func(args ...string) *executil.Command {
		return executil.Cmd("git", args...).Dir(tmpDir).Capture()
	}

	git("init", "-q").Run().Success()
	git("config", "user.name", userName).Run().Success()
	git("config", "user.email", userEmail).Run().Success()
	git("remote", "add", "origin", remoteURL).Run().Success()

	// Fetch existing gh-pages branch to preserve inactive channels
	fetchRes := git("fetch", "--depth", "1", "origin", "gh-pages:refs/heads/gh-pages").Run()
	if fetchRes.IsSuccess() {
		git("checkout", "-q", "gh-pages").Run().Success()
	} else {
		git("checkout", "-q", "--orphan", "gh-pages").Run().Success()
	}

	// Ensure .nojekyll exists
	must.Must(os.WriteFile(filepath.Join(tmpDir, ".nojekyll"), []byte(""), 0o644))

	// Copy install.sh to root if available
	installSrc := filepath.Join(opts.RootDir, "install.sh")
	if _, err := os.Stat(installSrc); err == nil {
		copyFile(installSrc, filepath.Join(tmpDir, "install.sh"))
	}

	// Write root index.html
	must.Must(os.WriteFile(filepath.Join(tmpDir, "index.html"), []byte(GenerateRootIndex()), 0o644))

	// Prepare each channel
	for _, ch := range opts.Channels {
		fmt.Printf("==> Updating release channel: %s\n", ch)
		PrepareChannel(tmpDir, opts.DistDir, ch, opts.Version)
	}

	// Stage all files
	git("add", "-A").Run().Success()

	// Create single orphaned commit with zero parents
	treeHash := git("write-tree").Run().Success().StdoutString()
	commitMsg := fmt.Sprintf("release(%s): %s", strings.Join(opts.Channels, "+"), time.Now().UTC().Format(time.RFC3339))
	commitHash := git("commit-tree", treeHash, "-m", commitMsg).Run().Success().StdoutString()

	git("update-ref", "refs/heads/gh-pages", commitHash).Run().Success()

	if opts.DryRun {
		fmt.Printf("==> Dry run: skipping remote push (commit %s verified)\n", commitHash)
		return
	}

	fmt.Println("==> Force pushing single orphaned commit to origin gh-pages...")
	git("push", "-f", "origin", "gh-pages:refs/heads/gh-pages").Run().Success()
	fmt.Printf("==> Successfully published to gh-pages channels: %s\n", strings.Join(opts.Channels, ", "))
}
