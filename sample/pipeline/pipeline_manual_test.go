package main

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestManualRunBuild(t *testing.T) {
	type testScenario struct {
		name string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		defer func() {
			_ = os.RemoveAll("target")
		}()

		require.NotPanics(t, func() {
			RunBuild(context.Background())
		})

		_, err := os.Stat("target/bin/execllel-linux-amd64")
		require.NoError(t, err)
		_, err = os.Stat("target/bin/execllel-darwin-arm64")
		require.NoError(t, err)
		_, err = os.Stat("target/bin/execllel-windows-amd64.exe")
		require.NoError(t, err)
	}

	t.Run("Executes complete build pipeline end-to-end", func(t *testing.T) {
		check(t, testScenario{
			name: "full pipeline execution",
		})
	})
}
