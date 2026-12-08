package shsgit

import (
	"fmt"
	"os"
	"strconv"

	"github.com/infinity6-ai/execllel/internal/executil"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/spf13/pflag"
)

var (
	// UpstreamCheck verifies that the current Git branch is in sync with its upstream tracking branch.
	// If no upstream tracking branch exists (@{u}), it reports and succeeds.
	UpstreamCheck = procs.Register(&procs.Proc{
		Name: "shs/git/upstream-check.llel",
		Run: must.Catch(func() {
			fs := pflag.NewFlagSet("upstream-check", pflag.ContinueOnError)
			dir := fs.StringP("dir", "C", "", "Path to repository directory (defaults to current directory)")

			must.Must(fs.Parse(os.Args[1:]))

			targetDir := *dir
			if targetDir == "" && len(fs.Args()) > 0 {
				targetDir = fs.Arg(0)
			}

			// 1. Check if upstream tracking branch exists
			revParseCmd := executil.Cmd("git", "rev-parse", "--verify", "@{u}").Capture()
			if targetDir != "" {
				revParseCmd.Dir(targetDir)
			}
			upstreamRes := revParseCmd.Run()
			if !upstreamRes.IsSuccess() {
				fmt.Println("upstream tracking branch '@{u}' not configured (skipping sync check)")
				return
			}

			// 2. Count unpushed commits relative to upstream
			revListCmd := executil.Cmd("git", "rev-list", "--count", "@{u}..HEAD").Capture()
			if targetDir != "" {
				revListCmd.Dir(targetDir)
			}
			unpushedRes := revListCmd.Run().Success()

			count := must.Must1(strconv.Atoi(unpushedRes.StdoutString()))
			if count > 0 {
				fmt.Fprintf(os.Stderr, "error: branch has %d unpushed commit(s) relative to upstream '@{u}'\n", count)
				must.Must(fmt.Errorf("branch has %d unpushed commit(s) relative to upstream '@{u}'", count))
			}

			fmt.Println("branch is in sync with upstream '@{u}'")
		}),
	})
)
