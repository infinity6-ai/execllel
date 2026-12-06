package version_test

import (
	"testing"

	"github.com/infinity6-ai/execllel/version"
	"github.com/stretchr/testify/require"
)

func TestUnitVersion(t *testing.T) {
	require.Equal(t, "v0.0.1", version.Version())
}
