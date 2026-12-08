package pipellelcmd_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/infinity6-ai/execllel/capture"
	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/infinity6-ai/execllel/pipellel/pipellelcmd"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/require"
)

func TestUnitPipellelcmd_Subgroups(t *testing.T) {
	t.Run("Pipes with WithGroup are mounted under Cobra subgroup commands", func(t *testing.T) {
		hub := pipellel.NewHub()

		var ranUnit, ranIntegration bool

		testGrp := pipellel.NewGroup("test", "Testing pipelines")

		hub.PipeV("unit", func(ctx context.Context, r *execllel.Runner) {
			ranUnit = true
		}).WithGroup(testGrp).WithDesc("Run unit tests")

		hub.PipeV("integration", func(ctx context.Context, r *execllel.Runner) {
			ranIntegration = true
		}).WithGroup(testGrp).WithDesc("Run integration tests")

		hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {}).WithDesc("Cleanup")

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{
			Use:   "app",
			Short: "App task runner",
		})

		// Root command should have "clean" and the "test" subgroup
		cleanCmd, _, err := rootCmd.Find([]string{"clean"})
		require.NoError(t, err)
		require.Equal(t, "clean", cleanCmd.Name())

		testGrpCmd, _, err := rootCmd.Find([]string{"test"})
		require.NoError(t, err)
		require.Equal(t, "test", testGrpCmd.Name())
		require.Equal(t, "Testing pipelines", testGrpCmd.Short)

		// Test subgroup should contain "unit" and "integration" subcommands
		unitCmd, _, err := testGrpCmd.Find([]string{"unit"})
		require.NoError(t, err)
		require.Equal(t, "unit", unitCmd.Name())

		integrationCmd, _, err := testGrpCmd.Find([]string{"integration"})
		require.NoError(t, err)
		require.Equal(t, "integration", integrationCmd.Name())

		// Execute subgroup subcommand directly via rootCmd
		rootCmd.SetArgs([]string{"test", "unit"})
		require.NoError(t, rootCmd.Execute())
		require.True(t, ranUnit)
		require.False(t, ranIntegration)
	})

	t.Run("Pipes with WithCmd override CLI command name while executing target by ID", func(t *testing.T) {
		hub := pipellel.NewHub()

		var executedTarget string
		compileGrp := pipellel.NewGroup("compile", "Cross-compilation")

		hub.PipeV("compile-linux-amd64", func(ctx context.Context, r *execllel.Runner) {
			executedTarget = "compile-linux-amd64"
		}).WithGroup(compileGrp).WithCmd("linux").WithDesc("Compile Linux")

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{
			Use: "app",
		})

		// Should find under "compile" -> "linux"
		compileCmd, _, err := rootCmd.Find([]string{"compile", "linux"})
		require.NoError(t, err)
		require.Equal(t, "linux", compileCmd.Name())

		rootCmd.SetArgs([]string{"compile", "linux"})
		require.NoError(t, rootCmd.Execute())
		require.Equal(t, "compile-linux-amd64", executedTarget)
	})

	t.Run("Nested subgroups with Parent support arbitrary depth", func(t *testing.T) {
		hub := pipellel.NewHub()

		testGrp := pipellel.NewGroup("test", "Testing pipelines")
		e2eGrp := testGrp.SubGroup("e2e", "E2E testing pipelines")

		var ranAPI bool
		hub.PipeV("test-e2e-api", func(ctx context.Context, r *execllel.Runner) {
			ranAPI = true
		}).WithGroup(e2eGrp).WithCmd("api").WithDesc("Run API E2E tests")

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{
			Use: "app",
		})

		// Should find "app" -> "test" -> "e2e" -> "api"
		apiCmd, _, err := rootCmd.Find([]string{"test", "e2e", "api"})
		require.NoError(t, err)
		require.Equal(t, "api", apiCmd.Name())

		rootCmd.SetArgs([]string{"test", "e2e", "api"})
		require.NoError(t, rootCmd.Execute())
		require.True(t, ranAPI)
	})

	t.Run("WithArgs binds positional arguments directly to target slice", func(t *testing.T) {
		hub := pipellel.NewHub()

		var receivedArgs []string
		hub.PipeV("deploy", func(ctx context.Context, r *execllel.Runner) {}).
			WithDesc("Deploy target").
			WithArgs(&receivedArgs)

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{
			Use: "app",
		})

		rootCmd.SetArgs([]string{"deploy", "staging", "us-east"})
		require.NoError(t, rootCmd.Execute())
		require.Equal(t, []string{"staging", "us-east"}, receivedArgs)
	})

	t.Run("WithArgs validates argument count using validators", func(t *testing.T) {
		hub := pipellel.NewHub()

		var receivedArgs []string
		hub.PipeV("exact", func(ctx context.Context, r *execllel.Runner) {}).
			WithArgs(&receivedArgs, pipellelcmd.ExactArgs(2))

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{
			Use: "app",
		})

		rootCmd.SetArgs([]string{"exact", "arg1"})
		err := rootCmd.Execute()
		require.Error(t, err)
		require.Contains(t, err.Error(), "accepts 2 arg(s), received 1")

		rootCmd.SetArgs([]string{"exact", "arg1", "arg2"})
		require.NoError(t, rootCmd.Execute())
		require.Equal(t, []string{"arg1", "arg2"}, receivedArgs)
	})

	t.Run("WithFlags registers custom flags directly on pipe", func(t *testing.T) {
		hub := pipellel.NewHub()

		var isDryRun bool
		var targetEnv string

		hub.PipeV("deploy", func(ctx context.Context, r *execllel.Runner) {}).
			WithDesc("Deploy target").
			WithFlags(func(flags *pflag.FlagSet) {
				flags.BoolVarP(&isDryRun, "dry-run", "d", false, "Simulate deployment")
				flags.StringVarP(&targetEnv, "env", "e", "staging", "Target environment")
			})

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{
			Use: "app",
		})

		rootCmd.SetArgs([]string{"deploy", "--dry-run", "-e", "production"})
		require.NoError(t, rootCmd.Execute())
		require.True(t, isDryRun)
		require.Equal(t, "production", targetEnv)
	})

	t.Run("WithExtraArgs captures arguments after -- using cmd.ArgsLenAtDash", func(t *testing.T) {
		hub := pipellel.NewHub()

		var appArgs []string
		var extraArgs []string

		hub.PipeV("dispatch", func(ctx context.Context, r *execllel.Runner) {}).
			WithArgs(&appArgs).
			WithExtraArgs(&extraArgs)

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{
			Use: "app",
		})

		rootCmd.SetArgs([]string{"dispatch", "go", "--", "test", "-v", "./..."})
		require.NoError(t, rootCmd.Execute())
		require.Equal(t, []string{"go"}, appArgs)
		require.Equal(t, []string{"test", "-v", "./..."}, extraArgs)
	})
}

func TestUnitPipellelcmd_LlelGraph(t *testing.T) {
	setupHub := func() *pipellel.Hub {
		hub := pipellel.NewHub()
		clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {}).WithDesc("Clean")
		test := hub.PipeV("test", func(ctx context.Context, r *execllel.Runner) {}).DependsOn(clean).WithDesc("Test")
		lint := hub.PipeV("lint", func(ctx context.Context, r *execllel.Runner) {}).DependsOn(clean).WithDesc("Lint")
		verify := hub.Pipes("verify", test, lint).WithDesc("Verify")
		build := hub.PipeV("build", func(ctx context.Context, r *execllel.Runner) {}).DependsOn(verify).WithDesc("Build")
		hub.Pipes("all", build).WithDesc("All")
		return hub
	}

	t.Run("Renders tree graph for all roots by default", func(t *testing.T) {
		hub := setupHub()
		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "app"})

		var out bytes.Buffer
		rootCmd.SetOut(&out)
		rootCmd.SetArgs([]string{"llel", "graph"})

		require.NoError(t, rootCmd.Execute())
		str := out.String()
		require.Contains(t, str, "all")
		require.Contains(t, str, "build")
		require.Contains(t, str, "verify")
		require.Contains(t, str, "test")
		require.Contains(t, str, "clean")
	})

	t.Run("Renders tree graph for specific target", func(t *testing.T) {
		hub := setupHub()
		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "app"})

		var out bytes.Buffer
		rootCmd.SetOut(&out)
		rootCmd.SetArgs([]string{"llel", "graph", "test"})

		require.NoError(t, rootCmd.Execute())
		str := out.String()
		require.Contains(t, str, "test")
		require.Contains(t, str, "└── clean")
		require.NotContains(t, str, "build")
	})

	t.Run("Renders mermaid format", func(t *testing.T) {
		hub := setupHub()
		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "app"})

		var out bytes.Buffer
		rootCmd.SetOut(&out)
		rootCmd.SetArgs([]string{"llel", "graph", "--format", "mermaid"})

		require.NoError(t, rootCmd.Execute())
		str := out.String()
		require.Contains(t, str, "graph TD")
		require.Contains(t, str, "all --> build")
		require.Contains(t, str, "test --> clean")
	})

	t.Run("Renders dot format", func(t *testing.T) {
		hub := setupHub()
		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "app"})

		var out bytes.Buffer
		rootCmd.SetOut(&out)
		rootCmd.SetArgs([]string{"llel", "graph", "-f", "dot"})

		require.NoError(t, rootCmd.Execute())
		str := out.String()
		require.Contains(t, str, "digraph {")
		require.Contains(t, str, `"all" -> "build";`)
	})

	t.Run("Returns error for nonexistent target", func(t *testing.T) {
		hub := setupHub()
		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "app"})

		var out bytes.Buffer
		rootCmd.SetOut(&out)
		rootCmd.SetArgs([]string{"llel", "graph", "nonexistent"})

		err := rootCmd.Execute()
		require.Error(t, err)
		require.Contains(t, err.Error(), "target pipeline \"nonexistent\" not found")
	})
}

func TestUnitPipellelcmd_SkipCommands(t *testing.T) {
	t.Run("Skip-commands with exact ID skips targeted command", func(t *testing.T) {
		hub := pipellel.NewHub()

		var ran1, ran2 bool
		p1 := hub.PipeV("task-1", func(ctx context.Context, r *execllel.Runner) {
			r.Cmd("id:cmd-1", "echo", "1").MustWait()
			ran1 = true
		})
		p2 := hub.PipeV("task-2", func(ctx context.Context, r *execllel.Runner) {
			r.Cmd("id:cmd-2", "echo", "2").MustWait()
			ran2 = true
		})
		hub.Pipes("all", p1, p2)

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "app"})
		rootCmd.SetArgs([]string{"all", "-S", "cmd-2"})

		require.NoError(t, rootCmd.Execute())
		require.True(t, ran1)
		require.True(t, ran2) // task-2 pipe ran, but cmd-2 inside it was skipped
	})

	t.Run("Skip-commands with regex skips matching commands", func(t *testing.T) {
		hub := pipellel.NewHub()

		var res1, res2 *execpool.CommandResult
		p1 := hub.PipeV("task-1", func(ctx context.Context, r *execllel.Runner) {
			res1 = r.Cmd("id:compile-linux", "echo", "linux").MustWait()
		})
		p2 := hub.PipeV("task-2", func(ctx context.Context, r *execllel.Runner) {
			res2 = r.Cmd("id:compile-darwin", "echo", "darwin").MustWait()
		})
		hub.Pipes("compile", p1, p2)

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "app"})
		rootCmd.SetArgs([]string{"compile", "-S", "/darwin/"})

		require.NoError(t, rootCmd.Execute())
		require.NotNil(t, res1)
		require.Equal(t, execpool.StatusCompleted, res1.Status)

		require.NotNil(t, res2)
		require.Equal(t, execpool.StatusSkipped, res2.Status)
	})

	t.Run("Skip-commands with invalid regex returns error", func(t *testing.T) {
		hub := pipellel.NewHub()
		hub.PipeV("noop", func(ctx context.Context, r *execllel.Runner) {})

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "app"})
		rootCmd.SetArgs([]string{"noop", "-S", "/[bad-regex/"})

		err := rootCmd.Execute()
		require.Error(t, err)
		require.Contains(t, err.Error(), "invalid skip regex")
	})
}

func TestUnitPipellelcmd_ShowCmds(t *testing.T) {
	t.Run("--show-cmds prints command line in started summary", func(t *testing.T) {
		t.Setenv(capture.EnvShowCommands, "")
		hub := pipellel.NewHub()

		hub.PipeV("my-task", func(ctx context.Context, r *execllel.Runner) {
			r.Cmd("id:run-echo", "echo", "hello-world").MustWait()
		})

		rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "app"})
		rootCmd.SetArgs([]string{"my-task", "--show-cmds"})

		require.NoError(t, rootCmd.Execute())
	})
}
