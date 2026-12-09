package shcobra

import (
	"os"

	"github.com/infinity6-ai/execllel/procs"
	"github.com/spf13/cobra"
)

// Register converts a cobra.Command into an execllel virtual proc and registers it
// in the default procs registry.
//
// Arguments passed when launching the virtual proc (via .Cmd(), .Command(), or runner)
// are forwarded to the Cobra command via cmd.SetArgs(os.Args[1:]), enabling full Cobra routing
// across command trees, subcommands, command groups, persistent flags, and hooks.
//
// Panics if cmd is nil, name is empty, or if name is already registered.
func Register(name string, cmd *cobra.Command) *procs.Proc {
	if cmd == nil {
		panic("shcobra: cannot register nil cobra.Command")
	}

	cmd.SilenceErrors = true
	cmd.SilenceUsage = true

	return procs.Register(&procs.Proc{
		Name: name,
		Run: func() error {
			cmd.SetArgs(os.Args[1:])
			return cmd.Execute()
		},
	})
}
