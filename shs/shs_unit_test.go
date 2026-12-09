package shs_test

import (
	"testing"

	"github.com/infinity6-ai/execllel/procs"
	"github.com/infinity6-ai/execllel/shs"
	"github.com/stretchr/testify/require"
)

func TestUnitShs_Register(t *testing.T) {
	shs.Register()

	expectedProcs := []string{
		"shs/os/rm.llel",
		"shs/os/mkdir.llel",
		"shs/os/touch.llel",
		"shs/os/cp.llel",
		"shs/os/mv.llel",
		"shs/os/clean.llel",
		"shs/git/tag-exists.llel",
		"shs/git/porcelain-check.llel",
		"shs/git/upstream-check.llel",
	}

	for _, procName := range expectedProcs {
		t.Run("Proc registered: "+procName, func(t *testing.T) {
			require.True(t, procs.Has(procName), "expected proc %q to be registered", procName)
		})
	}
}
