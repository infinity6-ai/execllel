package sample

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

// Prepare constructs the sample rootCmd with all testing subcommands.
func Prepare(ctx context.Context) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "sample",
		Short: "Test harness CLI for execllel test suites",
	}

	rootCmd.AddCommand(newEchoCommand())
	rootCmd.AddCommand(newSleepCommand())
	rootCmd.AddCommand(newExitCommand())
	rootCmd.AddCommand(newEnvCommand())
	rootCmd.AddCommand(newStreamCommand())
	rootCmd.AddCommand(newTrapCommand())

	return rootCmd
}

// Execute runs the rootCmd.
func Execute(rootCmd *cobra.Command) {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newEchoCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "echo [args...]",
		Short: "Prints arguments separated by space",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintln(cmd.OutOrStdout(), strings.Join(args, " "))
		},
	}
}

func newSleepCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "sleep [duration]",
		Short: "Sleeps for the specified duration (e.g. 500ms, 2s)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := time.ParseDuration(args[0])
			if err != nil {
				return fmt.Errorf("invalid duration %s: %w", args[0], err)
			}
			time.Sleep(d)
			return nil
		},
	}
}

func newExitCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "exit [code]",
		Short: "Exits immediately with the given exit code",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			code, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("invalid exit code %s: %w", args[0], err)
			}
			os.Exit(code)
			return nil
		},
	}
}

func newEnvCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "env [key]",
		Short: "Prints the value of an environment variable",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintln(cmd.OutOrStdout(), os.Getenv(args[0]))
		},
	}
}

func newStreamCommand() *cobra.Command {
	var stdoutMsg, stderrMsg string

	cmd := &cobra.Command{
		Use:   "stream",
		Short: "Emits messages to stdout and stderr",
		Run: func(cmd *cobra.Command, args []string) {
			if stdoutMsg != "" {
				fmt.Fprintln(cmd.OutOrStdout(), stdoutMsg)
			}
			if stderrMsg != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), stderrMsg)
			}
		},
	}

	cmd.Flags().StringVar(&stdoutMsg, "stdout", "", "Message to write to stdout")
	cmd.Flags().StringVar(&stderrMsg, "stderr", "", "Message to write to stderr")
	return cmd
}

func newTrapCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "trap",
		Short: "Waits until a signal is caught, then exits",
		Run: func(cmd *cobra.Command, args []string) {
			sigChan := make(chan os.Signal, 1)
			signal.Notify(sigChan, syscall.SIGTERM, syscall.SIGINT)

			fmt.Fprintln(cmd.OutOrStdout(), "ready")

			sig := <-sigChan
			fmt.Fprintf(cmd.OutOrStdout(), "caught signal: %s\n", sig)
		},
	}
}
