//go:build !testcover

package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/infinity6-ai/execllel/capture"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/plannedllel"
	"github.com/infinity6-ai/execllel/procpool"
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
	Color             string
	SkipCommands      []string
	ShowCmds          bool
}

// AddExecutionFlags registers execution flags onto the given cobra.Command.
func AddExecutionFlags(cmd *cobra.Command, flags *ExecutionFlags) {
	cmd.Flags().IntVarP(&flags.MaxProcs, "max-procs", "j", 0, "Maximum number of parallel processes (default: unlimited)")
	cmd.Flags().BoolVarP(&flags.Verbose, "verbose", "v", false, "Display execution summary to stderr")
	cmd.Flags().StringVar(&flags.Results, "results", "", "Write JSON execution results to destination (file path, '-', ':stdout', or ':stderr')")
	cmd.Flags().BoolVar(&flags.WithCapturePrefix, "with-capture-prefix", false, "Stream process stdout and stderr to stderr with prefixed [id:1] and [id:2] line tags")
	cmd.Flags().IntVar(&flags.CaptureMaxLine, "capture-max-line", 0, "Maximum line byte size for line capturing before splitting into incomplete chunks (default: 64KB)")
	cmd.Flags().BoolVar(&flags.FastFail, "fast-fail", false, "Do not start any new commands if a command fails (waits for currently running commands)")
	cmd.Flags().StringVar(&flags.Color, "color", "auto", "Configure color output (auto, always, never)")
	cmd.Flags().StringSliceVarP(&flags.SkipCommands, "skip-commands", "S", nil, "Skip execution of commands by ID (comma-separated, or /regex/)")
	cmd.Flags().BoolVar(&flags.ShowCmds, "show-cmds", false, "Print full command line when tasks start")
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

func (s *syncWriter) Unwrap() io.Writer {
	return s.w
}

// ExecutePlan executes the given plannedllel.Plan using the specified execution flags and command streams.
func ExecutePlan(ctx context.Context, cmd *cobra.Command, plan *plannedllel.Plan, flags ExecutionFlags) error {
	if flags.MaxProcs > 0 {
		plan.MaxConcurrency = flags.MaxProcs
		procpool.SetDefault(procpool.New(flags.MaxProcs))
		must.Must(os.Setenv(procpool.EnvMaxProcs, strconv.Itoa(flags.MaxProcs)))
	}

	var fastFailMu sync.Mutex
	var fastFailed bool

	safeOutWriter := &syncWriter{w: cmd.OutOrStdout()}
	safeErrWriter := &syncWriter{w: cmd.ErrOrStderr()}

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

	var colorOpt *bool
	switch strings.ToLower(flags.Color) {
	case "always", "true", "1":
		enabled := true
		colorOpt = &enabled
	case "never", "false", "0":
		disabled := false
		colorOpt = &disabled
	}

	var cap *capture.Capture
	if flags.WithCapturePrefix || flags.Verbose {
		cap = capture.New(capture.Options{
			Out:          safeErrWriter,
			MaxLineLen:   flags.CaptureMaxLine,
			IDWidth:      maxIDLen,
			Color:        colorOpt,
			ShowCommands: flags.ShowCmds,
		})
		defer func() { _ = cap.Close() }()
	}

	skipFilter, err := execpool.ParseSkipFilter(flags.SkipCommands...)
	if err != nil {
		return err
	}

	origBefore := plan.BeforeProcess
	plan.BeforeProcess = func(c *plannedllel.Command) error {
		if skipFilter != nil && skipFilter.Matches(c.Command.ID) {
			if flags.Verbose && cap != nil {
				cap.Skipped(c.Command.ID)
			}
			return plannedllel.ErrSkip
		}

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

		if flags.Verbose && cap != nil {
			cap.StartedCommand(&c.Command)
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

		if cap != nil && res.Command != nil {
			if flags.Verbose {
				if res.IsSkipped {
					cap.Skipped(res.Command.Command.ID)
				} else {
					cap.Completed(res.Result)
				}
			} else if flags.WithCapturePrefix {
				cap.Done(res.Command.Command.ID)
			}
		}
		return origIgnore, origErr
	}

	waitErr := plannedllel.Run(ctx, plan)

	if flags.WithCapturePrefix && cap != nil {
		if err := cap.Close(); err != nil {
			return fmt.Errorf("failed to close capture engine: %w", err)
		}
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
