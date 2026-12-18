package version_test

import (
	"strings"
	"testing"

	"github.com/infinity6-ai/execllel/version"
	"github.com/stretchr/testify/require"
)

func TestUnitVersion(t *testing.T) {
	type testScenario struct {
		customVal   string
		wantExact   string
		wantPrefix  string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		version.SetCustomVersion(s.customVal)
		defer version.SetCustomVersion("")

		got := version.Version()
		if s.wantExact != "" {
			require.Equal(t, s.wantExact, got)
		}
		if s.wantPrefix != "" {
			require.True(t, strings.HasPrefix(got, s.wantPrefix), "expected version %q to have prefix %q", got, s.wantPrefix)
		}
	}

	t.Run("Default version is returned with v prefix when customVersion is empty", func(t *testing.T) {
		check(t, testScenario{
			customVal:  "",
			wantPrefix: "v0.",
		})
	})

	t.Run("Custom version overrides default version", func(t *testing.T) {
		check(t, testScenario{
			customVal: "v1.2.3-edge.abcdef1",
			wantExact: "v1.2.3-edge.abcdef1",
		})
	})
}
