package procpool_test

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/infinity6-ai/execllel/procpool"
	"github.com/stretchr/testify/require"
)

func TestUnitProcpool_Capacity(t *testing.T) {
	type testScenario struct {
		inputCapacity int
		wantSize      int
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		p := procpool.New(s.inputCapacity)
		require.Equal(t, s.wantSize, p.Size())
	}

	t.Run("Default 0 adopts host GOMAXPROCS", func(t *testing.T) {
		check(t, testScenario{
			inputCapacity: 0,
			wantSize:      runtime.GOMAXPROCS(0),
		})
	})

	t.Run("Explicit positive capacity is preserved", func(t *testing.T) {
		check(t, testScenario{
			inputCapacity: 4,
			wantSize:      4,
		})
	})

	t.Run("Negative capacity indicates unlimited", func(t *testing.T) {
		check(t, testScenario{
			inputCapacity: -1,
			wantSize:      -1,
		})
	})
}

func TestUnitProcpool_AcquireRelease(t *testing.T) {
	p := procpool.New(2)
	require.Equal(t, 0, p.Active())

	rel1, err := p.Acquire(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, p.Active())

	rel2, err := p.Acquire(t.Context())
	require.NoError(t, err)
	require.Equal(t, 2, p.Active())

	// Releasing first token
	rel1()
	require.Equal(t, 1, p.Active())

	// Calling release again is idempotent
	rel1()
	require.Equal(t, 1, p.Active())

	// Releasing second token
	rel2()
	require.Equal(t, 0, p.Active())
}

func TestUnitProcpool_ContextCancellation(t *testing.T) {
	p := procpool.New(1)

	rel, err := p.Acquire(t.Context())
	require.NoError(t, err)
	defer rel()

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	_, err = p.Acquire(ctx)
	require.Error(t, err)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestUnitProcpool_TryAcquire(t *testing.T) {
	p := procpool.New(1)

	rel, ok := p.TryAcquire()
	require.True(t, ok)
	require.NotNil(t, rel)
	defer rel()

	// Pool is full, TryAcquire should fail immediately
	_, ok = p.TryAcquire()
	require.False(t, ok)
}

func TestUnitProcpool_DefaultAndSetDefault(t *testing.T) {
	t.Cleanup(func() {
		procpool.ResetDefault()
	})

	procpool.ResetDefault()
	t.Setenv(procpool.EnvMaxProcs, "3")

	def := procpool.Default()
	require.NotNil(t, def)
	require.Equal(t, 3, def.Size())

	// SetDefault overrides Default
	custom := procpool.New(10)
	procpool.SetDefault(custom)
	require.Equal(t, custom, procpool.Default())
	require.Equal(t, 10, procpool.Default().Size())
}
