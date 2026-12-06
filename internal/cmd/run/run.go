//go:build !testcover

package run

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/infinity6-ai/execllel/internal/cmd/runner"
	"github.com/infinity6-ai/execllel/plannedllel"
	"github.com/spf13/cobra"
)

type runFlags struct {
	runner.ExecutionFlags
}

// Prepare registers the run command under the given parent command.
func Prepare(ctx context.Context, parentCmd *cobra.Command) {
	parentCmd.AddCommand(NewCommand(ctx))
}

// NewCommand creates and returns a new cobra.Command for the run operation.
func NewCommand(ctx context.Context) *cobra.Command {
	flags := &runFlags{}

	cmd := &cobra.Command{
		Use:           "run <plan.json | ->",
		Short:         "Execute an execllel parallel plan",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			var data []byte
			var err error

			if args[0] == "-" {
				data, err = io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return fmt.Errorf("failed to read plan from stdin: %w", err)
				}
				if len(data) == 0 {
					return fmt.Errorf("no plan provided via stdin")
				}
			} else {
				data, err = os.ReadFile(args[0])
				if err != nil {
					return fmt.Errorf("failed to read plan file %s: %w", args[0], err)
				}
			}

			var plan plannedllel.Plan
			if err := json.Unmarshal(data, &plan); err != nil {
				return fmt.Errorf("invalid plan format: %w", err)
			}

			if cmd.Flags().Changed("max-procs") || flags.MaxProcs > 0 {
				plan.MaxConcurrency = flags.MaxProcs
			}

			return runner.ExecutePlan(cmd.Context(), cmd, &plan, flags.ExecutionFlags)
		},
	}

	runner.AddExecutionFlags(cmd, &flags.ExecutionFlags)

	return cmd
}
