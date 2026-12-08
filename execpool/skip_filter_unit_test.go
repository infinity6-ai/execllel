package execpool_test

import (
	"testing"

	"github.com/infinity6-ai/execllel/execpool"
	"github.com/stretchr/testify/require"
)

func TestUnitSkipFilter_Exact(t *testing.T) {
	sf, err := execpool.ParseSkipFilter("lint,tidy", " clean , test ")
	require.NoError(t, err)
	require.False(t, sf.Empty())

	require.True(t, sf.Matches("lint"))
	require.True(t, sf.Matches("tidy"))
	require.True(t, sf.Matches("clean"))
	require.True(t, sf.Matches("test"))
	require.False(t, sf.Matches("build"))
	require.False(t, sf.Matches("compile"))
}

func TestUnitSkipFilter_Regex(t *testing.T) {
	t.Run("Valid regex matches target IDs", func(t *testing.T) {
		sf, err := execpool.ParseSkipFilter("/^compile-darwin-.*/")
		require.NoError(t, err)
		require.False(t, sf.Empty())

		require.True(t, sf.Matches("compile-darwin-amd64"))
		require.True(t, sf.Matches("compile-darwin-arm64"))
		require.False(t, sf.Matches("compile-linux-amd64"))
		require.False(t, sf.Matches("verify"))
	})

	t.Run("Partial regex without anchors", func(t *testing.T) {
		sf, err := execpool.ParseSkipFilter("/darwin|windows/")
		require.NoError(t, err)

		require.True(t, sf.Matches("compile-darwin-amd64"))
		require.True(t, sf.Matches("compile-windows-arm64"))
		require.False(t, sf.Matches("compile-linux-amd64"))
	})

	t.Run("Invalid regex returns error", func(t *testing.T) {
		_, err := execpool.ParseSkipFilter("/[unclosed-regex/")
		require.Error(t, err)
		require.Contains(t, err.Error(), "invalid skip regex")
	})
}

func TestUnitSkipFilter_Combined(t *testing.T) {
	sf, err := execpool.ParseSkipFilter("lint", "/darwin/")
	require.NoError(t, err)

	require.True(t, sf.Matches("lint"))
	require.True(t, sf.Matches("compile-darwin-amd64"))
	require.False(t, sf.Matches("tidy"))
	require.False(t, sf.Matches("compile-linux-amd64"))
}

func TestUnitSkipFilter_NilAndEmpty(t *testing.T) {
	var nilFilter *execpool.SkipFilter
	require.False(t, nilFilter.Matches("test"))
	require.True(t, nilFilter.Empty())

	emptyFilter, err := execpool.ParseSkipFilter("", "   ")
	require.NoError(t, err)
	require.True(t, emptyFilter.Empty())
	require.False(t, emptyFilter.Matches("test"))
}
