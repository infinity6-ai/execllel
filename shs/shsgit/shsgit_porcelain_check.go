package shsgit

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/infinity6-ai/execllel/procs"
	"github.com/spf13/pflag"
)

var (
	// PorcelainCheck verifies that the Git working tree has no uncommitted or untracked changes.
	PorcelainCheck = procs.Register(&procs.Proc{
		Name: "shs/git/porcelain-check.llel",
		Run: func() error {
			fs := pflag.NewFlagSet("porcelain-check", pflag.ContinueOnError)
			dir := fs.StringP("dir", "C", "", "Path to repository directory (defaults to current directory)")

			if err := fs.Parse(os.Args[1:]); err != nil {
				return err
			}

			targetDir := *dir
			if targetDir == "" && len(fs.Args()) > 0 {
				targetDir = fs.Arg(0)
			}

			cmd := exec.Command("git", "status", "--porcelain")
			if targetDir != "" {
				cmd.Dir = targetDir
			}

			out, err := cmd.Output()
			if err != nil {
				return fmt.Errorf("shs/git/porcelain-check: failed to run git status: %w", err)
			}

			trimmed := strings.TrimSpace(string(out))
			if trimmed != "" {
				fmt.Fprintf(os.Stderr, "error: uncommitted changes in working directory:\n%s\n", trimmed)
				return fmt.Errorf("uncommitted changes in working directory:\n%s", trimmed)
			}

			fmt.Println("working tree is clean")
			return nil
		},
	})
)
