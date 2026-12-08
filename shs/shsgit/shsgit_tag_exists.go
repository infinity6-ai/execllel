package shsgit

import (
	"fmt"
	"os"
	"strings"

	"github.com/infinity6-ai/execllel/internal/executil"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/spf13/pflag"
)

var (
	// TagExists checks whether a Git release tag exists locally or on remote origin.
	// Supports --not / -n to invert the check (succeeds if tag does NOT exist).
	TagExists = procs.Register(&procs.Proc{
		Name: "shs/git/tag-exists.llel",
		Run: func() error {
			fs := pflag.NewFlagSet("tag-exists", pflag.ContinueOnError)
			notExists := fs.BoolP("not", "n", false, "Fail if the release tag already exists (succeed if it does not)")
			localOnly := fs.Bool("local-only", false, "Check local tags only")
			remoteOnly := fs.Bool("remote-only", false, "Check remote tags only")
			remote := fs.StringP("remote", "r", "origin", "Remote repository name")

			if err := fs.Parse(os.Args[1:]); err != nil {
				return err
			}

			tag := fs.Arg(0)
			if tag == "" {
				return fmt.Errorf("shs/git/tag-exists: tag argument is required")
			}

			found := false
			var locations []string

			// 1. Check local tag (instant: 1ms)
			if !*remoteOnly {
				if executil.Success("", "git", "rev-parse", "-q", "--verify", "refs/tags/"+tag) {
					found = true
					locations = append(locations, "locally")
				}
			}

			// 2. Query remote origin live without downloading objects (~50ms)
			if !found && !*localOnly {
				env := os.Environ()
				if os.Getenv("GIT_SSH_COMMAND") == "" {
					env = append(env, "GIT_SSH_COMMAND=ssh")
				}
				res, err := executil.Exec(executil.Options{
					Name: "git",
					Args: []string{"ls-remote", "--tags", *remote, "refs/tags/" + tag},
					Env:  env,
				})
				if err == nil && len(strings.TrimSpace(res.Stdout)) > 0 {
					found = true
					locations = append(locations, "on "+*remote)
				}
			}

			if *notExists {
				if found {
					locStr := strings.Join(locations, ", ")
					fmt.Fprintf(os.Stderr, "error: tag %q already exists (%s)\n", tag, locStr)
					return fmt.Errorf("tag %q already exists (%s)", tag, locStr)
				}
				fmt.Printf("tag %q does not exist\n", tag)
				return nil
			}

			if !found {
				fmt.Fprintf(os.Stderr, "error: tag %q does not exist\n", tag)
				return fmt.Errorf("tag %q does not exist", tag)
			}

			locStr := strings.Join(locations, ", ")
			fmt.Printf("tag %q exists (%s)\n", tag, locStr)
			return nil
		},
	})
)
