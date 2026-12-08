//go:build !testcover

package cmdexecllel

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"

	"github.com/infinity6-ai/execllel/internal/cmd/pool"
	"github.com/infinity6-ai/execllel/internal/cmd/run"
	"github.com/infinity6-ai/execllel/internal/cmd/update"
	"github.com/infinity6-ai/execllel/version"
	"github.com/spf13/cobra"
)

// Prepare builds and registers all top-level CLI commands.
func Prepare(ctx context.Context) *cobra.Command {
	var rootCmd = &cobra.Command{
		Version: version.Version(),
		Use:     "execllel",
		Short:   "execllel",
	}

	rootCmd.AddCommand(&cobra.Command{
		Use: "version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "%s\n", version.Version())
		},
	})

	run.Prepare(ctx, rootCmd)
	pool.Prepare(ctx, rootCmd)
	update.Prepare(ctx, rootCmd)

	return rootCmd
}

// Execute handles CLI execution with signal trapping, forwarding, and graceful process group termination.
func Execute(ctx context.Context, rootCmd *cobra.Command) {
	sigChan := make(chan os.Signal, 2)
	signal.Notify(sigChan, shutdownSignals...)
	defer signal.Stop(sigChan)

	if len(userSignals) > 0 {
		userChan := make(chan os.Signal, 4)
		signal.Notify(userChan, userSignals...)
		defer signal.Stop(userChan)

		go func() {
			for sig := range userChan {
				fmt.Fprintf(os.Stderr, "* * operational signal forwarded: %s\n", sig)
			}
		}()
	}

	sigCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var caughtSig os.Signal
	var sigMu sync.Mutex

	go func() {
		sig, ok := <-sigChan
		if !ok {
			return
		}
		sigMu.Lock()
		caughtSig = sig
		sigMu.Unlock()

		fmt.Fprintf(os.Stderr, "\n* * signal received: %s (shutting down...)\n", sig)
		cancel()

		// Listen for a second signal to force terminate
		secSig, ok := <-sigChan
		if ok {
			fmt.Fprintf(os.Stderr, "\n* * force killing on second signal (%s)...\n", secSig)
			os.Exit(exitCodeForSignal(secSig))
		}
	}()

	if err := rootCmd.ExecuteContext(sigCtx); err != nil {
		sigMu.Lock()
		sig := caughtSig
		sigMu.Unlock()

		if sig != nil {
			os.Exit(exitCodeForSignal(sig))
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
