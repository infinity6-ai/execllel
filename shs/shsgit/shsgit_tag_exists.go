package shsgit

import (
	"fmt"
	"os"
	"strings"

	"github.com/infinity6-ai/execllel/execz"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/spf13/pflag"
)

var (
	// TagExists checks whether a Git release tag exists locally or on remote origin.
	// Supports --not / -n to invert the check (succeeds if tag does NOT exist).
	TagExists = procs.Register(&procs.Proc{
		Name: "shs/git/tag-exists.llel",
		Run: must.Catch(func() {
			fs := pflag.NewFlagSet("tag-exists", pflag.ContinueOnError)
			dir := fs.StringP("dir", "C", "", "Path to repository directory (defaults to current directory)")
			notExists := fs.BoolP("not", "n", false, "Fail if the release tag already exists (succeed if it does not)")
			localOnly := fs.Bool("local-only", false, "Check local tags only")
			remoteOnly := fs.Bool("remote-only", false, "Check remote tags only")
			remote := fs.StringP("remote", "r", "origin", "Remote repository name")

			must.Must(fs.Parse(os.Args[1:]))

			tag := fs.Arg(0)
			if tag == "" {
				must.Must(fmt.Errorf("shs/git/tag-exists: tag argument is required"))
			}

			targetDir := *dir

			found := false
			var locations []string

			// 1. Check local tag (instant: 1ms)
			if !*remoteOnly {
				cmd := execz.Cmd("git", "rev-parse", "-q", "--verify", "refs/tags/"+tag)
				if targetDir != "" {
					cmd.Dir(targetDir)
				}
				res := cmd.Run()
				if res.IsSuccess() {
					found = true
					locations = append(locations, "locally")
				}
			}

			// 2. Query remote origin live without downloading objects (~50ms)
			if !found && !*localOnly {
				cmd := execz.Cmd("git", "ls-remote", "--tags", *remote, "refs/tags/"+tag).
					CaptureStdoutOnly()
				if targetDir != "" {
					cmd.Dir(targetDir)
				}
				res := cmd.Run()
				if res.IsSuccess() && len(res.StdoutString()) > 0 {
					found = true
					locations = append(locations, "on "+*remote)
				}
			}

			if *notExists {
				if found {
					locStr := strings.Join(locations, ", ")
					fmt.Fprintf(os.Stderr, "error: tag %q already exists (%s)\n", tag, locStr)
					must.Must(fmt.Errorf("tag %q already exists (%s)", tag, locStr))
				}
				fmt.Printf("tag %q does not exist\n", tag)
				return
			}

			if !found {
				fmt.Fprintf(os.Stderr, "error: tag %q does not exist\n", tag)
				must.Must(fmt.Errorf("tag %q does not exist", tag))
			}

			locStr := strings.Join(locations, ", ")
			fmt.Printf("tag %q exists (%s)\n", tag, locStr)
		}),
	})
)
