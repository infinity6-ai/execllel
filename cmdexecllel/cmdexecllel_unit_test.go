package cmdexecllel_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/infinity6-ai/execllel/cmdexecllel"
	"github.com/infinity6-ai/execllel/version"
	"github.com/stretchr/testify/require"
)

func TestUnitCmdExecllel_Prepare(t *testing.T) {
	ctx := context.Background()
	cmd := cmdexecllel.Prepare(ctx)

	require.NotNil(t, cmd)
	require.Equal(t, "execllel", cmd.Use)
	require.Equal(t, version.Version(), cmd.Version)

	versionCmd, _, err := cmd.Find([]string{"version"})
	require.NoError(t, err)
	require.NotNil(t, versionCmd)
	require.Equal(t, "version", versionCmd.Use)

	runCmd, _, err := cmd.Find([]string{"run"})
	require.NoError(t, err)
	require.NotNil(t, runCmd)
	require.Equal(t, "run <plan.json | ->", runCmd.Use)

	poolCmd, _, err := cmd.Find([]string{"pool"})
	require.NoError(t, err)
	require.NotNil(t, poolCmd)
	require.Equal(t, "pool [flags] <inputs.txt | -> [-- <command...>]", poolCmd.Use)

	updateCmd, _, err := cmd.Find([]string{"update"})
	require.NoError(t, err)
	require.NotNil(t, updateCmd)
	require.Equal(t, "update", updateCmd.Use)
}

func TestUnitCmdExecllel_Version(t *testing.T) {
	ctx := context.Background()
	cmd := cmdexecllel.Prepare(ctx)

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"version"})

	err := cmd.ExecuteContext(ctx)
	require.NoError(t, err)
	require.Contains(t, buf.String(), version.Version())
}
