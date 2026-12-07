package pipellel_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/stretchr/testify/require"
)

func TestUnitHub_ExecutionDAG(t *testing.T) {
	t.Run("Runs targets respecting DAG dependencies once", func(t *testing.T) {
		hub := pipellel.NewHub()

		executed := make(map[string]int)
		var mu sync.Mutex
		record := func(name string) {
			mu.Lock()
			executed[name]++
			mu.Unlock()
		}

		clean := hub.Pipe("clean", "cleanup", func(ctx context.Context, r *execllel.Runner) error {
			record("clean")
			return nil
		})

		codegen := hub.Pipe("codegen", "gen", func(ctx context.Context, r *execllel.Runner) error {
			record("codegen")
			return nil
		}).DependsOn(clean)

		backend := hub.Pipe("backend", "build backend", func(ctx context.Context, r *execllel.Runner) error {
			record("backend")
			time.Sleep(10 * time.Millisecond) // Simulate work
			return nil
		}).DependsOn(codegen)

		frontend := hub.Pipe("frontend", "build frontend", func(ctx context.Context, r *execllel.Runner) error {
			record("frontend")
			time.Sleep(10 * time.Millisecond)
			return nil
		}).DependsOn(codegen)

		hub.Pipe("release", "release app", func(ctx context.Context, r *execllel.Runner) error {
			record("release")
			return nil
		}).DependsOn(backend, frontend)

		err := hub.Run(t.Context(), "release", execllel.Options{}, false)
		require.NoError(t, err)

		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, 1, executed["clean"])
		require.Equal(t, 1, executed["codegen"])
		require.Equal(t, 1, executed["backend"])
		require.Equal(t, 1, executed["frontend"])
		require.Equal(t, 1, executed["release"])
	})

	t.Run("DependsOnNames accepts string names", func(t *testing.T) {
		hub := pipellel.NewHub()
		var order []string
		var mu sync.Mutex

		hub.Pipe("step1", "first step", func(ctx context.Context, r *execllel.Runner) error {
			mu.Lock()
			order = append(order, "step1")
			mu.Unlock()
			return nil
		})

		hub.Pipe("step2", "second step", func(ctx context.Context, r *execllel.Runner) error {
			mu.Lock()
			order = append(order, "step2")
			mu.Unlock()
			return nil
		}).DependsOnNames("step1")

		err := hub.Run(t.Context(), "step2", execllel.Options{}, false)
		require.NoError(t, err)

		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, []string{"step1", "step2"}, order)
	})

	t.Run("DependsOn accepts direct *Pipe references", func(t *testing.T) {
		hub := pipellel.NewHub()
		var order []string
		var mu sync.Mutex

		p1 := hub.Pipe("step1", "first step", func(ctx context.Context, r *execllel.Runner) error {
			mu.Lock()
			order = append(order, "step1")
			mu.Unlock()
			return nil
		})

		p2 := hub.Pipe("step2", "second step", func(ctx context.Context, r *execllel.Runner) error {
			mu.Lock()
			order = append(order, "step2")
			mu.Unlock()
			return nil
		}).DependsOn(p1)

		err := hub.Run(t.Context(), p2.Name, execllel.Options{}, false)
		require.NoError(t, err)

		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, []string{"step1", "step2"}, order)
	})

	t.Run("PipeV executes void function successfully", func(t *testing.T) {
		hub := pipellel.NewHub()
		executed := false

		p := hub.PipeV("void-task", "does something without returning error", func(ctx context.Context, r *execllel.Runner) {
			executed = true
		})

		err := hub.Run(t.Context(), p.Name, execllel.Options{}, false)
		require.NoError(t, err)
		require.True(t, executed)
	})

	t.Run("PipeV recovers panic as error", func(t *testing.T) {
		hub := pipellel.NewHub()

		p := hub.PipeV("failing-void", "panics on error", func(ctx context.Context, r *execllel.Runner) {
			panic(fmt.Errorf("synthetic must error"))
		})

		err := hub.Run(t.Context(), p.Name, execllel.Options{}, false)
		require.Error(t, err)
		require.Contains(t, err.Error(), "synthetic must error")
	})

	t.Run("Fails if target unknown", func(t *testing.T) {
		hub := pipellel.NewHub()
		err := hub.Run(t.Context(), "unknown", execllel.Options{}, false)
		require.Error(t, err)
		require.Contains(t, err.Error(), "unknown pipeline")
	})
}