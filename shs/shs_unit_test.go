package shs_test

import (
	"testing"

	"github.com/infinity6-ai/execllel/procs"
	"github.com/infinity6-ai/execllel/shs"
	"github.com/infinity6-ai/execllel/shs/shsgit"
	"github.com/infinity6-ai/execllel/shs/shsgo"
	"github.com/infinity6-ai/execllel/shs/shsos"
	"github.com/stretchr/testify/require"
)

func TestUnitShs_Register(t *testing.T) {
	t.Run("shsos.Register registers os procs", func(t *testing.T) {
		shsos.Register()
		osProcs := []string{
			"shs/os/rm.llel",
			"shs/os/mkdir.llel",
			"shs/os/touch.llel",
			"shs/os/cp.llel",
			"shs/os/mv.llel",
			"shs/os/clean.llel",
			"shs/os/chmod.llel",
		}
		for _, name := range osProcs {
			require.True(t, procs.Has(name), "expected proc %q to be registered", name)
		}
	})

	t.Run("shsgit.Register registers git procs", func(t *testing.T) {
		shsgit.Register()
		gitProcs := []string{
			"shs/git/tag-exists.llel",
			"shs/git/porcelain-check.llel",
			"shs/git/upstream-check.llel",
		}
		for _, name := range gitProcs {
			require.True(t, procs.Has(name), "expected proc %q to be registered", name)
		}
	})

	t.Run("shsgo.Register registers go procs", func(t *testing.T) {
		shsgo.Register()
		goProcs := []string{
			"shs/go/work-init.llel",
		}
		for _, name := range goProcs {
			require.True(t, procs.Has(name), "expected proc %q to be registered", name)
		}
	})

	t.Run("shs.Register registers all procs", func(t *testing.T) {
		shs.Register()
		allProcs := []string{
			"shs/os/rm.llel",
			"shs/os/mkdir.llel",
			"shs/os/touch.llel",
			"shs/os/cp.llel",
			"shs/os/mv.llel",
			"shs/os/clean.llel",
			"shs/os/chmod.llel",
			"shs/git/tag-exists.llel",
			"shs/git/porcelain-check.llel",
			"shs/git/upstream-check.llel",
			"shs/go/work-init.llel",
		}
		for _, name := range allProcs {
			require.True(t, procs.Has(name), "expected proc %q to be registered", name)
		}
	})

	t.Run("shs.Init returns false in standard execution", func(t *testing.T) {
		// When EnvProc is not set, shs.Init() initializes procs and returns false
		executed := shs.Init()
		require.False(t, executed)
	})
}
