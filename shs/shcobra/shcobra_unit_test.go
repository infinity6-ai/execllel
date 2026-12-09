package shcobra_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/infinity6-ai/execllel/shs/shcobra"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if procs.Init() {
		return
	}
	os.Exit(m.Run())
}

func TestUnitShcobra_Register(t *testing.T) {
	type testScenario struct {
		name        string
		cmd         *cobra.Command
		expectPanic bool
		panicMsg    string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		if s.expectPanic {
			require.PanicsWithValue(t, s.panicMsg, func() {
				shcobra.Register(s.name, s.cmd)
			})
			return
		}

		p := shcobra.Register(s.name, s.cmd)
		require.NotNil(t, p)
		require.Equal(t, s.name, p.Name)
		require.True(t, procs.Has(s.name))
		require.True(t, s.cmd.SilenceErrors)
		require.True(t, s.cmd.SilenceUsage)
	}

	t.Run("Panic on nil command", func(t *testing.T) {
		check(t, testScenario{
			name:        "shs/cobra/nil.llel",
			cmd:         nil,
			expectPanic: true,
			panicMsg:    "shcobra: cannot register nil cobra.Command",
		})
	})

	t.Run("Panic on empty proc name", func(t *testing.T) {
		check(t, testScenario{
			name:        "",
			cmd:         &cobra.Command{Use: "test"},
			expectPanic: true,
			panicMsg:    "procs: Proc name cannot be empty",
		})
	})

	t.Run("Panic on duplicate proc name registration", func(t *testing.T) {
		dupName := "shs/cobra/dup.llel"
		shcobra.Register(dupName, &cobra.Command{Use: "dup1"})

		check(t, testScenario{
			name:        dupName,
			cmd:         &cobra.Command{Use: "dup2"},
			expectPanic: true,
			panicMsg:    fmt.Sprintf("procs: %q is already registered", dupName),
		})
	})

	t.Run("Successful registration", func(t *testing.T) {
		cmd := &cobra.Command{Use: "valid"}
		check(t, testScenario{
			name: "shs/cobra/valid.llel",
			cmd:  cmd,
		})
	})
}

// Global registration of test procs for subprocess execution in TestUnitShcobra_Execution.
var (
	testSimpleProc = shcobra.Register("shs/test/simple.llel", newSimpleTestCmd())
	testTreeProc   = shcobra.Register("shs/test/tree.llel", newTreeTestCmd())
)

func newSimpleTestCmd() *cobra.Command {
	var prefix string
	cmd := &cobra.Command{
		Use: "simple [outfile] [text]",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 {
				return fmt.Errorf("simple requires outfile and text")
			}
			content := prefix + args[1]
			if err := os.WriteFile(args[0], []byte(content), 0644); err != nil {
				return fmt.Errorf("failed to write output: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&prefix, "prefix", "", "Prefix text")
	return cmd
}

func newTreeTestCmd() *cobra.Command {
	var verbose bool
	rootCmd := &cobra.Command{
		Use: "app",
	}
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Verbose output")

	opsGroup := &cobra.Group{
		ID:    "ops",
		Title: "Operations Commands",
	}
	rootCmd.AddGroup(opsGroup)

	// Subcommand under ops group
	opsCmd := &cobra.Command{
		Use:     "touch [file]",
		GroupID: "ops",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			content := "touch"
			if verbose {
				content = "touch:verbose"
			}
			if err := os.WriteFile(args[0], []byte(content), 0644); err != nil {
				return fmt.Errorf("failed to touch file: %w", err)
			}
			return nil
		},
	}
	rootCmd.AddCommand(opsCmd)

	// Failing subcommand
	failCmd := &cobra.Command{
		Use:  "fail",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("intentional failure in failCmd")
		},
	}
	rootCmd.AddCommand(failCmd)

	// Nested subcommand: db migrate [file]
	dbCmd := &cobra.Command{
		Use: "db",
	}
	migrateCmd := &cobra.Command{
		Use:  "migrate [file]",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := os.WriteFile(args[0], []byte("migrated"), 0644); err != nil {
				return fmt.Errorf("failed to write migration: %w", err)
			}
			return nil
		},
	}
	dbCmd.AddCommand(migrateCmd)
	rootCmd.AddCommand(dbCmd)

	return rootCmd
}

func TestUnitShcobra_Execution(t *testing.T) {
	type testScenario struct {
		proc     *procs.Proc
		args     func(tmpDir string) []string
		validate func(t *testing.T, tmpDir string)
		wantErr  bool
		errMsg   string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		tmpDir := t.TempDir()

		var stdout, stderr bytes.Buffer
		runner := execllel.New(t.Context(), execllel.Options{
			Stdout: &stdout,
			Stderr: &stderr,
		})
		defer func() { _ = runner.Close() }()

		args := s.args(tmpDir)
		job := s.proc.Cmd(runner, args...)
		res, err := job.WaitResult()

		if s.wantErr {
			require.Error(t, err)
			if s.errMsg != "" {
				errText := stderr.String() + " " + err.Error()
				if res != nil && res.ErrMessage != "" {
					errText += " " + res.ErrMessage
				}
				require.Contains(t, errText, s.errMsg)
			}
			return
		}

		require.NoError(t, err)
		if s.validate != nil {
			s.validate(t, tmpDir)
		}
	}

	t.Run("Simple command with flag and arguments", func(t *testing.T) {
		check(t, testScenario{
			proc: testSimpleProc,
			args: func(tmpDir string) []string {
				outFile := filepath.Join(tmpDir, "out.txt")
				return []string{"--prefix", "MSG: ", outFile, "hello world"}
			},
			validate: func(t *testing.T, tmpDir string) {
				content, err := os.ReadFile(filepath.Join(tmpDir, "out.txt"))
				require.NoError(t, err)
				require.Equal(t, "MSG: hello world", string(content))
			},
		})
	})

	t.Run("Subcommand in command group with persistent flag", func(t *testing.T) {
		check(t, testScenario{
			proc: testTreeProc,
			args: func(tmpDir string) []string {
				outFile := filepath.Join(tmpDir, "touched.txt")
				return []string{"--verbose", "touch", outFile}
			},
			validate: func(t *testing.T, tmpDir string) {
				content, err := os.ReadFile(filepath.Join(tmpDir, "touched.txt"))
				require.NoError(t, err)
				require.Equal(t, "touch:verbose", string(content))
			},
		})
	})

	t.Run("Nested subcommand db migrate", func(t *testing.T) {
		check(t, testScenario{
			proc: testTreeProc,
			args: func(tmpDir string) []string {
				outFile := filepath.Join(tmpDir, "schema.sql")
				return []string{"db", "migrate", outFile}
			},
			validate: func(t *testing.T, tmpDir string) {
				content, err := os.ReadFile(filepath.Join(tmpDir, "schema.sql"))
				require.NoError(t, err)
				require.Equal(t, "migrated", string(content))
			},
		})
	})

	t.Run("Subcommand returns error", func(t *testing.T) {
		check(t, testScenario{
			proc: testTreeProc,
			args: func(tmpDir string) []string {
				return []string{"fail"}
			},
			wantErr: true,
			errMsg:  "intentional failure in failCmd",
		})
	})

	t.Run("Subcommand exact args validation failure", func(t *testing.T) {
		check(t, testScenario{
			proc: testTreeProc,
			args: func(tmpDir string) []string {
				// "touch" requires exactly 1 arg; passing none
				return []string{"touch"}
			},
			wantErr: true,
			errMsg:  "accepts 1 arg",
		})
	})
}
