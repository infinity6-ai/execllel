package pipellelcmd_test

import (
	"context"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/infinity6-ai/execllel/pipellel/pipellelcmd"
	"github.com/stretchr/testify/require"
)

func TestUnitPipellelcmd_Subgroups(t *testing.T) {
	t.Run("Pipes with WithGroup are mounted under Cobra subgroup commands", func(t *testing.T) {
		hub := pipellel.NewHub()

		var ranUnit, ranManual bool

		testGrp := pipellel.NewGroup("test", "Testing pipelines")

		hub.PipeV("unit", func(ctx context.Context, r *execllel.Runner) {
			ranUnit = true
		}).WithGroup(testGrp).WithDesc("Run unit tests")

		hub.PipeV("manual", func(ctx context.Context, r *execllel.Runner) {
			ranManual = true
		}).WithGroup(testGrp).WithDesc("Run manual tests")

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

		// Test subgroup should contain "unit" and "manual" subcommands
		unitCmd, _, err := testGrpCmd.Find([]string{"unit"})
		require.NoError(t, err)
		require.Equal(t, "unit", unitCmd.Name())

		manualCmd, _, err := testGrpCmd.Find([]string{"manual"})
		require.NoError(t, err)
		require.Equal(t, "manual", manualCmd.Name())

		// Execute subgroup subcommand directly via rootCmd
		rootCmd.SetArgs([]string{"test", "unit"})
		require.NoError(t, rootCmd.Execute())
		require.True(t, ranUnit)
		require.False(t, ranManual)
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
}
