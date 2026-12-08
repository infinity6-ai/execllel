package llelgit

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/infinity6-ai/execllel/procs"
)

var (
	// TagExists checks whether a Git release tag exists locally or on remote origin.
	// Supports --not to invert the check (succeeds if tag does NOT exist).
	TagExists = procs.Register(&procs.Proc{
		Name:    "llels/git/tag-exists.llel",
		Aliases: []string{"shs/shgit/tag-exists.llel", "shgit/tag-exists.llel", "tag-exists.llel"},
		Run: func() error {
			args := os.Args[1:]
			notExists := false
			localOnly := false
			remoteOnly := false
			remote := "origin"
			var tag string

			for i := 0; i < len(args); i++ {
				arg := args[i]
				switch {
				case arg == "--not" || arg == "-n":
					notExists = true
				case arg == "--local-only":
					localOnly = true
				case arg == "--remote-only":
					remoteOnly = true
				case strings.HasPrefix(arg, "--remote="):
					remote = strings.TrimPrefix(arg, "--remote=")
				case arg == "-r" || arg == "--remote":
					if i+1 < len(args) {
						remote = args[i+1]
						i++
					}
				case strings.HasPrefix(arg, "-"):
					// ignore unknown flags
				default:
					if tag == "" {
						tag = arg
					}
				}
			}

			if tag == "" {
				return fmt.Errorf("llels/git/tag-exists: tag argument is required")
			}

			found := false
			var locations []string

			// 1. Check local tag (instant: 1ms)
			if !remoteOnly {
				cmd := exec.Command("git", "rev-parse", "-q", "--verify", "refs/tags/"+tag)
				if err := cmd.Run(); err == nil {
					found = true
					locations = append(locations, "locally")
				}
			}

			// 2. Query remote origin live without downloading objects (~50ms)
			if !found && !localOnly {
				cmd := exec.Command("git", "ls-remote", "--tags", remote, "refs/tags/"+tag)
				if os.Getenv("GIT_SSH_COMMAND") == "" {
					cmd.Env = append(os.Environ(), "GIT_SSH_COMMAND=ssh")
				}
				out, err := cmd.Output()
				if err == nil && len(strings.TrimSpace(string(out))) > 0 {
					found = true
					locations = append(locations, "on "+remote)
				}
			}

			if notExists {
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
