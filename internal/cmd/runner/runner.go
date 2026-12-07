//go:build !testcover

package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"

	"github.com/infinity6-ai/execllel/capture"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/plannedllel"
	"github.com/spf13/cobra"
)

// ExecutionFlags encapsulates the common runtime execution flags for running parallel command plans.
type ExecutionFlags struct {
	MaxProcs          int
	Verbose           bool
	Results           string
	WithCapturePrefix bool
	CaptureMaxLine    int
	FastFail          bool
}

// AddExecutionFlags registers execution flags onto the given cobra.Command.
func AddExecutionFlags(cmd *cobra.Command, flags *ExecutionFlags) {
	cmd.Flags().IntVarP(&flags.MaxProcs, "max-procs", "j", 0, "Maximum number of parallel processes (default: unlimited)")
	cmd.Flags().BoolVarP(&flags.Verbose, "verbose", "v", false, "Display execution summary to stderr")
	cmd.Flags().StringVar(&flags.Results, "results", "", "Write JSON execution results to destination (file path, '-', ':stdout', or ':stderr')")
	cmd.Flags().BoolVar(&flags.WithCapturePrefix, "with-capture-prefix", false, "Stream process stdout and stderr to stderr with prefixed [id:1] and [id:2] line tags")
	cmd.Flags().IntVar(&flags.CaptureMaxLine, "capture-max-line", 0, "Maximum line byte size for line capturing before splitting into incomplete chunks (default: 64KB)")
	cmd.Flags().BoolVar(&flags.FastFail, "fast-fail", false, "Do not start any new commands if a command fails (waits for currently running commands)")
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// ExecutePlan executes the given plannedllel.Plan using the specified execution flags and command streams.
func ExecutePlan(ctx context.Context, cmd *cobra.Command, plan *plannedllel.Plan, flags ExecutionFlags) error {
	var fastFailMu sync.Mutex
	var fastFailed bool

	safeOutWriter := &syncWriter{w: cmd.OutOrStdout()}
	safeErrWriter := &syncWriter{w: cmd.ErrOrStderr()}

	var errMu sync.Mutex
	printErrLine := func(format string, args ...any) {
		errMu.Lock()
		defer errMu.Unlock()
		fmt.Fprintf(safeErrWriter, format, args...)
	}

	maxIDLen := 0
	if flags.WithCapturePrefix || flags.Verbose {
		for i := range plan.Commands {
			id := plan.Commands[i].Command.ID
			if id == "" {
				id = strconv.Itoa(i)
				plan.Commands[i].Command.ID = id
			}
			if len(id) > maxIDLen {
				maxIDLen = len(id)
			}
		}
	}

	var cap *capture.Capture
	if flags.WithCapturePrefix {
		cap = capture.New(capture.Options{
			Out:        safeErrWriter,
			MaxLineLen: flags.CaptureMaxLine,
			IDWidth:    maxIDLen,
		})
		defer func() { _ = cap.Close() }()
	}

	origBefore := plan.BeforeProcess
	plan.BeforeProcess = func(c *plannedllel.Command) error {
		if flags.FastFail {
			fastFailMu.Lock()
			failed := fastFailed
			fastFailMu.Unlock()
			if failed {
				return plannedllel.ErrSkip
			}
		}

		if origBefore != nil {
			if err := origBefore(c); err != nil {
				return err
			}
		}

		if flags.Verbose {
			printErrLine("%-*s * * started\n", maxIDLen, c.Command.ID)
		}

		if flags.WithCapturePrefix && cap != nil {
			if err := cap.AttachCommand(&c.Command); err != nil {
				return fmt.Errorf("failed to attach capture: %w", err)
			}
		} else {
			c.Command.Stdout = safeOutWriter
			c.Command.Stderr = safeErrWriter
		}
		return nil
	}

	origAfter := plan.AfterProcess
	plan.AfterProcess = func(res *plannedllel.Result) (bool, error) {
		var origIgnore bool
		var origErr error
		if origAfter != nil {
			origIgnore, origErr = origAfter(res)
		}

		if flags.FastFail && res.Result != nil && res.Result.Status != execpool.StatusCompleted && res.Command != nil && !res.Command.IgnoreError && !origIgnore {
			fastFailMu.Lock()
			fastFailed = true
			fastFailMu.Unlock()
		}

		if flags.WithCapturePrefix && cap != nil && res.Command != nil {
			cap.Done(res.Command.Command.ID)
		}

		if flags.Verbose && res.Command != nil {
			id := res.Command.Command.ID
			if res.IsSkipped {
				printErrLine("%-*s * * skipped\n", maxIDLen, id)
			} else {
				statusStr := "unknown"
				exitStr := "none"
				durStr := "unknown"
				if res.Result != nil {
					statusStr = string(res.Result.Status)
					if res.Result.StartTime != nil && res.Result.EndTime != nil {
						durStr = res.Result.EndTime.Sub(*res.Result.StartTime).String()
					}
					if res.Result.Signal != "" {
						printErrLine("%-*s * * %s (signal: %s, duration: %s)\n", maxIDLen, id, statusStr, res.Result.Signal, durStr)
					} else {
						if res.Result.ExitCode != nil {
							exitStr = fmt.Sprintf("%d", *res.Result.ExitCode)
						}
						printErrLine("%-*s * * %s (exit: %s, duration: %s)\n", maxIDLen, id, statusStr, exitStr, durStr)
					}
				} else {
					printErrLine("%-*s * * %s (exit: %s, duration: %s)\n", maxIDLen, id, statusStr, exitStr, durStr)
				}
			}
		}
		return origIgnore, origErr
	}

	waitErr := plannedllel.Run(ctx, plan)

	if flags.WithCapturePrefix && cap != nil {
		_ = cap.Close()
	}

	if flags.Results != "" {
		encoded, jsonErr := json.MarshalIndent(plan.Results, "", "  ")
		if jsonErr != nil {
			return fmt.Errorf("failed to encode results as json: %w", jsonErr)
		}
		switch flags.Results {
		case "-", ":stdout":
			fmt.Fprintln(safeOutWriter, string(encoded))
		case ":stderr":
			fmt.Fprintln(safeErrWriter, string(encoded))
		default:
			if writeErr := os.WriteFile(flags.Results, append(encoded, '\n'), 0644); writeErr != nil {
				return fmt.Errorf("failed to write results to %s: %w", flags.Results, writeErr)
			}
		}
	}

	if waitErr != nil {
		return fmt.Errorf("execution failed: %w", waitErr)
	}
	return nil
}
