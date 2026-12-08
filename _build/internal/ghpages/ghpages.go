package ghpages

import (
	"fmt"
	"os"

	"github.com/infinity6-ai/execllel/must"
)

// Options holds parameters for publishing releases to the orphaned gh-pages branch.
type Options struct {
	RootDir   string
	DistDir   string
	RemoteURL string
	Version   string
	Channels  []string
	DryRun    bool
}

// Publish builds the orphaned gh-pages release commit and pushes it to origin.
func Publish(opts Options) error {
	return must.Catch(func() {
		if opts.RootDir == "" {
			opts.RootDir = must.Must1(os.Getwd())
		}
		if opts.DistDir == "" {
			opts.DistDir = "target/dist"
		}
		if len(opts.Channels) == 0 {
			opts.Channels = []string{"edge"}
		}

		// Validate dist directory exists and is not empty
		entries, err := os.ReadDir(opts.DistDir)
		if err != nil || len(entries) == 0 {
			must.Must(fmt.Errorf("distribution directory %q is missing or empty; run dist first", opts.DistDir))
		}

		// Prepare isolated temporary workspace
		tmpDir := must.Must1(os.MkdirTemp("", "execllel-ghpages-*"))
		defer func() { _ = os.RemoveAll(tmpDir) }()

		// Initialize temp repository, checkout gh-pages, build commit and push
		publishGit(opts, tmpDir)
	})()
}
