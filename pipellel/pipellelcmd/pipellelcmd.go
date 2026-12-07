package pipellelcmd

import (
	"strings"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/internal/errutil"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/spf13/cobra"
)

// Options configures the root Cobra command generated for the Hub.
type Options struct {
	Use   string
	Short string
	Long  string
}

// Execute runs the Cobra command, catching panics with CatchAndExit and checking errors with errutil.Check.
func Execute(cmd *cobra.Command) {
	defer execllel.CatchAndExit()
	errutil.Check(cmd.Execute())
}

// New creates a ready-to-execute *cobra.Command for the specified Hub.
// It registers a subcommand for each pipeline node and adds execution flags.
func New(hub *pipellel.Hub, opts Options) *cobra.Command {
	if opts.Use == "" {
		opts.Use = "pipellel"
	}

	rootCmd := &cobra.Command{
		Use:   opts.Use,
		Short: opts.Short,
		Long:  opts.Long,
	}

	// Define global execution flags across all generated commands
	var maxProcs int
	var color string
	var failFast bool
	var skipDeps bool

	rootCmd.PersistentFlags().IntVarP(&maxProcs, "max-procs", "j", 0, "Maximum number of parallel processes (default: host CPUs)")
	rootCmd.PersistentFlags().StringVar(&color, "color", "auto", "Configure color output (auto, always, never)")
	rootCmd.PersistentFlags().BoolVar(&failFast, "fast-fail", false, "Abort execution of remaining pipelines if a step fails")
	rootCmd.PersistentFlags().BoolVar(&skipDeps, "skip-deps", false, "Skip execution of prerequisite pipeline dependencies")

	pipes := hub.All()

	makePipeCmd := func(pipe *pipellel.Pipe) *cobra.Command {
		cmdName := pipe.Command()
		targetName := pipe.Name
		cmd := &cobra.Command{
			Use:   cmdName,
			Short: pipe.Description,
			RunE: func(cmd *cobra.Command, args []string) error {
				defer execllel.CatchAndExit()

				var colorOpt *bool
				switch strings.ToLower(color) {
				case "always", "true", "1":
					enabled := true
					colorOpt = &enabled
				case "never", "false", "0":
					disabled := false
					colorOpt = &disabled
				}

				runOpts := pipellel.Options{
					Target:   targetName,
					FailFast: failFast,
					SkipDeps: skipDeps,
					Options: execllel.Options{
						MaxConcurrency: maxProcs,
						PrefixedOutput: true,
						Color:          colorOpt,
					},
				}

				return hub.Run(cmd.Context(), runOpts)
			},
		}

		if len(pipe.Deps) > 0 {
			cmd.Long = pipe.Description + "\n\nRequires: " + strings.Join(pipe.Deps, ", ")
		}
		return cmd
	}

	groupCmds := make(map[string]*cobra.Command)

	// 1. Mount top-level commands (pipes with no group)
	for _, pipe := range pipes {
		if pipe.Group == "" {
			cmd := makePipeCmd(pipe)
			groupCmds[pipe.Command()] = cmd
			if pipe.Name != pipe.Command() {
				groupCmds[pipe.Name] = cmd
			}
			rootCmd.AddCommand(cmd)
		}
	}

	// 2. Mount grouped commands under their parent subgroup
	for _, pipe := range pipes {
		if pipe.Group == "" {
			continue
		}

		grpCmd, exists := groupCmds[pipe.Group]
		if !exists {
			desc := pipe.GroupDesc
			if desc == "" {
				desc = pipe.Group + " command subgroup"
			}
			grpCmd = &cobra.Command{
				Use:   pipe.Group,
				Short: desc,
			}
			groupCmds[pipe.Group] = grpCmd
			rootCmd.AddCommand(grpCmd)
		} else if grpCmd.Short == grpCmd.Use && pipe.GroupDesc != "" {
			grpCmd.Short = pipe.GroupDesc
		}

		pipeCmd := makePipeCmd(pipe)
		grpCmd.AddCommand(pipeCmd)
	}

	return rootCmd
}
