package shsgit

import (
	"fmt"
	"os"

	"github.com/infinity6-ai/execllel/internal/executil"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/spf13/pflag"
)

var (
	// PorcelainCheck verifies that the Git working tree has no uncommitted or untracked changes.
	PorcelainCheck = procs.Register(&procs.Proc{
		Name: "shs/git/porcelain-check.llel",
		Run: must.Catch(func() {
			fs := pflag.NewFlagSet("porcelain-check", pflag.ContinueOnError)
			dir := fs.StringP("dir", "C", "", "Path to repository directory (defaults to current directory)")

			must.Must(fs.Parse(os.Args[1:]))

			targetDir := *dir
			if targetDir == "" && len(fs.Args()) > 0 {
				targetDir = fs.Arg(0)
			}

			cmd := executil.Cmd("git", "status", "--porcelain").Capture()
			if targetDir != "" {
				cmd.Dir(targetDir)
			}

			res := cmd.Run().Success()
			trimmed := res.StdoutString()
			if trimmed != "" {
				fmt.Fprintf(os.Stderr, "error: uncommitted changes in working directory:\n%s\n", trimmed)
				must.Must(fmt.Errorf("uncommitted changes in working directory:\n%s", trimmed))
			}

			fmt.Println("working tree is clean")
		}),
	})
)
