package llelgit_test

import (
	"os"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	llelgit "github.com/infinity6-ai/execllel/llels/git"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if procs.Init() {
		return
	}
	os.Exit(m.Run())
}

func TestUnitLlelgit_TagExists(t *testing.T) {
	t.Run("Existing tag succeeds on positive check", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := llelgit.TagExists.Cmd(runner, "v0.0.11")
		require.NoError(t, job.Wait())
	})

	t.Run("Existing tag fails with --not", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := llelgit.TagExists.Cmd(runner, "--not", "v0.0.11")
		require.Error(t, job.Wait())
	})

	t.Run("Non-existent tag succeeds with --not", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := llelgit.TagExists.Cmd(runner, "--not", "v999.999.999")
		require.NoError(t, job.Wait())
	})

	t.Run("Non-existent tag fails on positive check", func(t *testing.T) {
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := llelgit.TagExists.Cmd(runner, "v999.999.999")
		require.Error(t, job.Wait())
	})

	t.Run("TagExists.Command returns unsubmitted command", func(t *testing.T) {
		cmd := llelgit.TagExists.Command("--not", "v1.0.0")
		require.Equal(t, "llels/git/tag-exists.llel", cmd.Cmd[0])
		require.Equal(t, []string{"llels/git/tag-exists.llel", "--not", "v1.0.0"}, cmd.Cmd)
	})
}
