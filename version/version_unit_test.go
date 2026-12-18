package version_test

import (
	"testing"

	"github.com/infinity6-ai/execllel/version"
	"github.com/stretchr/testify/require"
)

func TestUnitVersion(t *testing.T) {
	type testScenario struct {
		customVal string
		want      string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		version.SetCustomVersion(s.customVal)
		defer version.SetCustomVersion("")

		got := version.Version()
		require.Equal(t, s.want, got)
	}

	t.Run("Default version is returned when customVersion is empty", func(t *testing.T) {
		check(t, testScenario{
			customVal: "",
			want:      "v0.0.23",
		})
	})

	t.Run("Custom version overrides default version", func(t *testing.T) {
		check(t, testScenario{
			customVal: "v1.2.3-edge.abcdef1",
			want:      "v1.2.3-edge.abcdef1",
		})
	})
}
