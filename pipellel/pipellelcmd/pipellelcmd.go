package pipellelcmd

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/infinity6-ai/execllel/capture"
	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/infinity6-ai/execllel/procpool"
	"github.com/spf13/cobra"
)

type argsKey struct{}
type cmdKey struct{}

// Args retrieves the command positional arguments passed to the pipeline via the CLI context.
func Args(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	if a, ok := ctx.Value(argsKey{}).([]string); ok {
		return a
	}
	return nil
}

// Command retrieves the active *cobra.Command executing the pipeline from context.
func Command(ctx context.Context) *cobra.Command {
	if ctx == nil {
		return nil
	}
	if c, ok := ctx.Value(cmdKey{}).(*cobra.Command); ok {
		return c
	}
	return nil
}

// Options configures the root Cobra command generated for the Hub.
type Options struct {
	Use   string
	Short string
	Long  string
}

// Execute runs the Cobra command, catching panics with CatchAndExit and checking errors with must.Must.
func Execute(cmd *cobra.Command) {
	defer execllel.CatchAndExit()
	must.Must(cmd.Execute())
}

// New creates a ready-to-execute *cobra.Command for the specified Hub.
// It registers a subcommand for each pipeline node and adds execution flags.
func New(hub *pipellel.Hub, opts Options) *cobra.Command {
	if opts.Use == "" {
		opts.Use = "pipellel"
	}

	desc := opts.Long
	if desc == "" {
		desc = opts.Short
	}
	if desc == "" {
		desc = opts.Use + " task runner"
	}
	longDesc := fmt.Sprintf("%s\n\nEnvironment Variables:\n  %-22s %s\n  %-22s %s\n  %-22s %s",
		desc,
		"EXECLLEL_MAX_PROCS", "Maximum number of parallel processes (default: host CPUs, overridable via -j)",
		"EXECLLEL_SHOW_COMMANDS", "Print full command line when tasks start (overridable via --show-cmds)",
		"NO_COLOR", "Disable ANSI color output (equivalent to --color never)",
	)

	// Define global execution flags across all generated commands
	var maxProcs int
	var color string
	var failFast bool
	var skipCommands []string
	var showCmds bool

	rootCmd := &cobra.Command{
		Use:   opts.Use,
		Short: opts.Short,
		Long:  longDesc,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("max-procs") || maxProcs > 0 {
				procpool.SetDefault(procpool.New(maxProcs))
				must.Must(os.Setenv(procpool.EnvMaxProcs, strconv.Itoa(maxProcs)))
			}
			if cmd.Flags().Changed("show-cmds") && showCmds {
				must.Must(os.Setenv(capture.EnvShowCommands, "1"))
			}
			return nil
		},
	}

	rootCmd.PersistentFlags().IntVarP(&maxProcs, "max-procs", "j", 0, "Maximum number of parallel processes (default: host CPUs, or EXECLLEL_MAX_PROCS)")
	rootCmd.PersistentFlags().StringVar(&color, "color", "auto", "Configure color output (auto, always, never)")
	rootCmd.PersistentFlags().BoolVar(&failFast, "fast-fail", false, "Abort execution of remaining pipelines if a step fails")
	rootCmd.PersistentFlags().StringSliceVarP(&skipCommands, "skip-commands", "S", nil, "Skip execution of commands by ID (comma-separated, or /regex/)")
	rootCmd.PersistentFlags().BoolVar(&showCmds, "show-cmds", false, "Print full command line when tasks start")

	pipes := hub.All()

	makePipeCmd := func(pipe *pipellel.Pipe) *cobra.Command {
		cmdName := pipe.Command()
		targetName := pipe.Name
		cmd := &cobra.Command{
			Use:   cmdName,
			Short: pipe.Description,
			RunE: func(cmd *cobra.Command, args []string) error {
				defer execllel.CatchAndExit()

				var pool *procpool.Pool
				if cmd.Flags().Changed("max-procs") || maxProcs > 0 {
					pool = procpool.New(maxProcs)
					procpool.SetDefault(pool)
					must.Must(os.Setenv(procpool.EnvMaxProcs, strconv.Itoa(maxProcs)))
				} else {
					pool = procpool.Default()
				}

				var colorOpt *bool
				switch strings.ToLower(color) {
				case "always", "true", "1":
					enabled := true
					colorOpt = &enabled
				case "never", "false", "0":
					disabled := false
					colorOpt = &disabled
				}

				skipFilter, err := execpool.ParseSkipFilter(skipCommands...)
				if err != nil {
					return err
				}

				isShowCmds := showCmds
				if !isShowCmds {
					switch strings.ToLower(os.Getenv(capture.EnvShowCommands)) {
					case "1", "true", "yes", "always":
						isShowCmds = true
					}
				}

				runOpts := pipellel.Options{
					Target:   targetName,
					FailFast: failFast,
					Options: execllel.Options{
						ProcPool:       pool,
						SkipFilter:     skipFilter,
						ShowCommands:   isShowCmds,
						PrefixedOutput: true,
						Color:          colorOpt,
					},
				}

				runCtx := context.WithValue(cmd.Context(), argsKey{}, args)
				runCtx = context.WithValue(runCtx, cmdKey{}, cmd)
				return hub.Run(runCtx, runOpts)
			},
		}

		if len(pipe.Deps) > 0 {
			cmd.Long = pipe.Description + "\n\nRequires: " + strings.Join(pipe.Deps, ", ")
		}

		if pipe.Flags != nil {
			pipe.Flags(cmd.Flags())
		}

		return cmd
	}

	groupCmds := make(map[string]*cobra.Command)

	// 1. Mount top-level commands (pipes with no group)
	for _, pipe := range pipes {
		if pipe.Group == nil {
			cmd := makePipeCmd(pipe)
			groupCmds[pipe.Command()] = cmd
			if pipe.Name != pipe.Command() {
				groupCmds[pipe.Name] = cmd
			}
			rootCmd.AddCommand(cmd)
		}
	}

	// resolveGroupCmd returns the *cobra.Command for a CmdGroup, creating and mounting
	// parent groups recursively up to rootCmd as needed.
	groupCmdMap := make(map[*pipellel.CmdGroup]*cobra.Command)

	var resolveGroupCmd func(grp *pipellel.CmdGroup) *cobra.Command
	resolveGroupCmd = func(grp *pipellel.CmdGroup) *cobra.Command {
		if cmd, ok := groupCmdMap[grp]; ok {
			return cmd
		}

		var parentCmd *cobra.Command
		if grp.Parent != nil {
			parentCmd = resolveGroupCmd(grp.Parent)
		} else {
			parentCmd = rootCmd
		}

		// Check if parentCmd already has a child with Use == grp.Name
		var grpCmd *cobra.Command
		for _, c := range parentCmd.Commands() {
			if c.Use == grp.Name {
				grpCmd = c
				break
			}
		}

		if grpCmd == nil {
			desc := grp.Desc
			if desc == "" {
				desc = grp.Name + " command subgroup"
			}
			grpCmd = &cobra.Command{
				Use:   grp.Name,
				Short: desc,
			}
			parentCmd.AddCommand(grpCmd)
		} else if grpCmd.Short == grpCmd.Use && grp.Desc != "" {
			grpCmd.Short = grp.Desc
		}

		groupCmdMap[grp] = grpCmd
		return grpCmd
	}

	// 2. Mount grouped commands under their parent subgroup (supporting arbitrary nesting)
	for _, pipe := range pipes {
		if pipe.Group == nil {
			continue
		}

		grpCmd := resolveGroupCmd(pipe.Group)
		pipeCmd := makePipeCmd(pipe)
		grpCmd.AddCommand(pipeCmd)
	}

	// 3. Mount built-in 'llel' engine introspection tools
	var hasLlel bool
	for _, c := range rootCmd.Commands() {
		if c.Name() == "llel" {
			hasLlel = true
			break
		}
	}
	if !hasLlel {
		rootCmd.AddCommand(newLlelCommand(hub))
	}

	return rootCmd
}
