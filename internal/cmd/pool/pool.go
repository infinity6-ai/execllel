//go:build !testcover

package pool

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/internal/cmd/runner"
	"github.com/infinity6-ai/execllel/plannedllel"
	"github.com/spf13/cobra"
)

type poolFlags struct {
	runner.ExecutionFlags
	cmdTemplate string
	placeholder string
	baseDir     string
	env         []string
	timeout     time.Duration
	ignoreError bool
	keepEmpty   bool
}

// Prepare registers the pool command under the given parent command.
func Prepare(ctx context.Context, parentCmd *cobra.Command) {
	parentCmd.AddCommand(NewCommand(ctx))
}

// NewCommand creates and returns a new cobra.Command for the pool operation.
func NewCommand(ctx context.Context) *cobra.Command {
	flags := &poolFlags{
		placeholder: ":execllel",
	}

	cmd := &cobra.Command{
		Use:   "pool [flags] <inputs.txt | -> [-- <command...>]",
		Short: "Execute a command template concurrently for each line of input",
		Example: `  # Run commands concurrently with 4 workers from an input file
  execllel pool --cmd '["echo", "prefix", ":execllel", "suffix"]' -j 4 inputs.txt

  # Read inputs from stdin
  cat inputs.txt | execllel pool --cmd '["echo", "prefix", ":execllel", "suffix"]' -

  # Using positional arguments for the command
  cat inputs.txt | execllel pool -j 4 - -- echo Item: :execllel

  # Using space-separated command template and custom placeholder
  execllel pool --cmd 'echo Item: {}' -I '{}' -v inputs.txt`,
		Args: func(cmd *cobra.Command, args []string) error {
			dash := cmd.ArgsLenAtDash()
			if dash == -1 {
				return cobra.ExactArgs(1)(cmd, args)
			}
			if dash != 1 {
				return fmt.Errorf("accepts 1 arg(s) before '--', received %d", dash)
			}
			if len(args) <= dash {
				return fmt.Errorf("expected command after '--'")
			}
			return nil
		},
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			dash := cmd.ArgsLenAtDash()
			var templateCmd []string
			if dash != -1 {
				if flags.cmdTemplate != "" {
					return fmt.Errorf("cannot use both --cmd flag and positional command arguments after '--'")
				}
				templateCmd = args[dash:]
			} else {
				if flags.cmdTemplate == "" {
					return fmt.Errorf("command template is required (via --cmd flag or positional arguments after '--')")
				}
				var err error
				templateCmd, err = ParseCommandTemplate(flags.cmdTemplate)
				if err != nil {
					return fmt.Errorf("failed to parse --cmd: %w", err)
				}
			}

			var reader io.Reader
			if args[0] == "-" {
				reader = cmd.InOrStdin()
			} else {
				file, err := os.Open(args[0])
				if err != nil {
					return fmt.Errorf("failed to open input file %s: %w", args[0], err)
				}
				defer file.Close()
				reader = file
			}

			var lines []string
			scanner := bufio.NewScanner(reader)
			buf := make([]byte, 64*1024)
			scanner.Buffer(buf, 10*1024*1024)
			for scanner.Scan() {
				line := strings.TrimRight(scanner.Text(), "\r")
				if !flags.keepEmpty && line == "" {
					continue
				}
				lines = append(lines, line)
			}
			if err := scanner.Err(); err != nil {
				return fmt.Errorf("failed to read input: %w", err)
			}

			if len(lines) == 0 {
				if args[0] == "-" {
					return fmt.Errorf("no inputs provided via stdin")
				}
				return fmt.Errorf("no inputs found in file %s", args[0])
			}

			placeholder := flags.placeholder
			if placeholder == "" {
				placeholder = ":execllel"
			}

			plannedCmds := make([]plannedllel.Command, len(lines))
			for i, line := range lines {
				id := strconv.Itoa(i + 1)
				cmdArgs := BuildCommandArgs(templateCmd, placeholder, line)

				c := execpool.Command{
					ID:      id,
					Cmd:     cmdArgs,
					Dir:     flags.baseDir,
					Env:     flags.env,
					Timeout: flags.timeout,
				}

				plannedCmds[i] = plannedllel.Command{
					Command:      c,
					Dependencies: []string{}, // independent roots for parallel execution
					IgnoreError:  flags.ignoreError,
				}
			}

			plan := plannedllel.Plan{
				MaxConcurrency: flags.MaxProcs,
				BaseDir:        flags.baseDir,
				Env:            flags.env,
				Commands:       plannedCmds,
			}

			return runner.ExecutePlan(cmd.Context(), cmd, &plan, flags.ExecutionFlags)
		},
	}

	runner.AddExecutionFlags(cmd, &flags.ExecutionFlags)

	cmd.Flags().StringVar(&flags.cmdTemplate, "cmd", "", "Command template to execute for each input line (supports JSON array or command line)")

	cmd.Flags().StringVarP(&flags.placeholder, "placeholder", "I", ":execllel", "Placeholder token in command template to be replaced by input line")
	cmd.Flags().StringVarP(&flags.baseDir, "base-dir", "C", "", "Base working directory for executed commands")
	cmd.Flags().StringSliceVar(&flags.env, "env", nil, "Environment variables to pass to commands (e.g. KEY=VAL)")
	cmd.Flags().DurationVar(&flags.timeout, "timeout", 0, "Per-command execution timeout duration (e.g. 30s, 5m)")
	cmd.Flags().BoolVar(&flags.ignoreError, "ignore-error", false, "Continue execution and exit cleanly even if commands fail")
	cmd.Flags().BoolVar(&flags.keepEmpty, "keep-empty", false, "Do not skip empty input lines")

	return cmd
}

// ParseCommandTemplate parses a command template string, either from JSON array syntax or shell words.
func ParseCommandTemplate(cmdStr string) ([]string, error) {
	trimmed := strings.TrimSpace(cmdStr)
	if trimmed == "" {
		return nil, fmt.Errorf("command template cannot be empty")
	}

	if strings.HasPrefix(trimmed, "[") {
		var parts []string
		if err := json.Unmarshal([]byte(trimmed), &parts); err != nil {
			return nil, fmt.Errorf("invalid json command array: %w", err)
		}
		if len(parts) == 0 {
			return nil, fmt.Errorf("command array cannot be empty")
		}
		return parts, nil
	}

	parts, err := SplitCommandLine(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid command template: %w", err)
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("command template cannot be empty")
	}
	return parts, nil
}

// SplitCommandLine splits a command line string into tokens respecting single and double quotes.
func SplitCommandLine(input string) ([]string, error) {
	var args []string
	var current strings.Builder
	inSingle := false
	inDouble := false
	escaped := false

	for i := 0; i < len(input); i++ {
		r := input[i]

		if escaped {
			current.WriteByte(r)
			escaped = false
			continue
		}

		if r == '\\' && !inSingle {
			escaped = true
			continue
		}

		if r == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}

		if r == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}

		if (r == ' ' || r == '\t' || r == '\n') && !inSingle && !inDouble {
			if current.Len() > 0 {
				args = append(args, current.String())
				current.Reset()
			}
			continue
		}

		current.WriteByte(r)
	}

	if inSingle || inDouble {
		return nil, fmt.Errorf("unclosed quote in command line")
	}
	if escaped {
		return nil, fmt.Errorf("trailing backslash in command line")
	}
	if current.Len() > 0 {
		args = append(args, current.String())
	}
	return args, nil
}

// BuildCommandArgs replaces occurrences of placeholder with line in template, or appends line if not found.
func BuildCommandArgs(template []string, placeholder string, line string) []string {
	if placeholder == "" {
		placeholder = ":execllel"
	}
	var replaced bool
	args := make([]string, len(template))
	for i, token := range template {
		if strings.Contains(token, placeholder) {
			args[i] = strings.ReplaceAll(token, placeholder, line)
			replaced = true
		} else {
			args[i] = token
		}
	}
	if !replaced {
		args = append(args, line)
	}
	return args
}
