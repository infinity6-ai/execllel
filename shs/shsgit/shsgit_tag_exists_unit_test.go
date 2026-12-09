package shsgit_test

import (
	"os"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/procs"
	shsgit "github.com/infinity6-ai/execllel/shs/shsgit"
	"github.com/infinity6-ai/execllel/version"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if procs.Init() {
		return
	}
	os.Exit(m.Run())
}

func TestUnitShsgit_TagExists(t *testing.T) {
	currVersion := version.Version()

	t.Run("Existing tag succeeds on positive check", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, currVersion)
		require.NoError(t, job.Wait())
	})

	t.Run("Existing tag fails with --not", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "--not", currVersion)
		require.Error(t, job.Wait())
	})

	t.Run("Existing tag fails with short -n", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "-n", currVersion)
		require.Error(t, job.Wait())
	})

	t.Run("Non-existent tag succeeds with --not", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "--not", "v999.999.999")
		require.NoError(t, job.Wait())
	})

	t.Run("Non-existent tag succeeds with short -n", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "-n", "v999.999.999")
		require.NoError(t, job.Wait())
	})

	t.Run("Non-existent tag fails on positive check", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "v999.999.999")
		require.Error(t, job.Wait())
	})

	t.Run("Missing tag returns error", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner)
		require.Error(t, job.Wait())
	})

	t.Run("Unknown flag returns error", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "--unknown-flag", currVersion)
		require.Error(t, job.Wait())
	})

	t.Run("TagExists.Command returns unsubmitted command", func(t *testing.T) {
		cmd := shsgit.TagExists.Command("--not", "v1.0.0")
		require.Equal(t, "shs/git/tag-exists.llel", cmd.Cmd[0])
		require.Equal(t, []string{"shs/git/tag-exists.llel", "--not", "v1.0.0"}, cmd.Cmd)
	})
}
