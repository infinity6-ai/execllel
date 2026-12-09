package shsgit_test

import (
	"os"
	"os/exec"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/procs"
	shsgit "github.com/infinity6-ai/execllel/shs/shsgit"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if procs.Init() {
		return
	}
	os.Exit(m.Run())
}

func createRepoWithTag(t *testing.T, tag string) string {
	t.Helper()
	dir := createTestRepo(t)
	cmd := exec.Command("git", "tag", tag)
	cmd.Dir = dir
	require.NoError(t, cmd.Run())
	return dir
}

func TestUnitShsgit_TagExists(t *testing.T) {
	const testTag = "v1.2.3"

	t.Run("Existing tag succeeds on positive check", func(t *testing.T) {
		dir := createRepoWithTag(t, testTag)
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "--dir", dir, "--local-only", testTag)
		require.NoError(t, job.Wait())
	})

	t.Run("Existing tag succeeds with -C flag", func(t *testing.T) {
		dir := createRepoWithTag(t, testTag)
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "-C", dir, "--local-only", testTag)
		require.NoError(t, job.Wait())
	})

	t.Run("Existing tag fails with --not", func(t *testing.T) {
		dir := createRepoWithTag(t, testTag)
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "--dir", dir, "--local-only", "--not", testTag)
		require.Error(t, job.Wait())
	})

	t.Run("Existing tag fails with short -n", func(t *testing.T) {
		dir := createRepoWithTag(t, testTag)
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "--dir", dir, "--local-only", "-n", testTag)
		require.Error(t, job.Wait())
	})

	t.Run("Non-existent tag succeeds with --not", func(t *testing.T) {
		dir := createTestRepo(t)
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "--dir", dir, "--local-only", "--not", "v999.999.999")
		require.NoError(t, job.Wait())
	})

	t.Run("Non-existent tag succeeds with short -n", func(t *testing.T) {
		dir := createTestRepo(t)
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "--dir", dir, "--local-only", "-n", "v999.999.999")
		require.NoError(t, job.Wait())
	})

	t.Run("Non-existent tag fails on positive check", func(t *testing.T) {
		dir := createTestRepo(t)
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		job := shsgit.TagExists.Cmd(runner, "--dir", dir, "--local-only", "v999.999.999")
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

		job := shsgit.TagExists.Cmd(runner, "--unknown-flag", testTag)
		require.Error(t, job.Wait())
	})

	t.Run("TagExists.Command returns unsubmitted command", func(t *testing.T) {
		cmd := shsgit.TagExists.Command("--not", "v1.0.0")
		require.Equal(t, "shs/git/tag-exists.llel", cmd.Cmd[0])
		require.Equal(t, []string{"shs/git/tag-exists.llel", "--not", "v1.0.0"}, cmd.Cmd)
	})
}
