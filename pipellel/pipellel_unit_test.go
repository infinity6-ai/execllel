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

		clean := hub.Pipe("clean", func(ctx context.Context, r *execllel.Runner) error {
			record("clean")
			return nil
		}).WithDesc("cleanup")

		codegen := hub.Pipe("codegen", func(ctx context.Context, r *execllel.Runner) error {
			record("codegen")
			return nil
		}).DependsOn(clean).WithDesc("gen")

		backend := hub.Pipe("backend", func(ctx context.Context, r *execllel.Runner) error {
			record("backend")
			time.Sleep(10 * time.Millisecond) // Simulate work
			return nil
		}).DependsOn(codegen).WithDesc("build backend")

		frontend := hub.Pipe("frontend", func(ctx context.Context, r *execllel.Runner) error {
			record("frontend")
			time.Sleep(10 * time.Millisecond)
			return nil
		}).DependsOn(codegen).WithDesc("build frontend")

		hub.Pipe("release", func(ctx context.Context, r *execllel.Runner) error {
			record("release")
			return nil
		}).DependsOn(backend, frontend).WithDesc("release app")

		err := hub.Run(t.Context(), pipellel.Options{Target: "release"})
		require.NoError(t, err)

		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, 1, executed["clean"])
		require.Equal(t, 1, executed["codegen"])
		require.Equal(t, 1, executed["backend"])
		require.Equal(t, 1, executed["frontend"])
		require.Equal(t, 1, executed["release"])
	})

	t.Run("Default description is name and WithDesc sets custom description", func(t *testing.T) {
		hub := pipellel.NewHub()
		p1 := hub.Pipe("auto-desc", nil)
		require.Equal(t, "auto-desc", p1.Description)

		p2 := hub.PipeV("custom-desc", nil).WithDesc("custom description")
		require.Equal(t, "custom description", p2.Description)
	})

	t.Run("WithGroup configures pipe Group with CmdGroup", func(t *testing.T) {
		hub := pipellel.NewHub()
		grp := pipellel.NewGroup("subgroup", "subgroup description")
		p := hub.Pipe("grouped-pipe", nil).WithGroup(grp)
		require.Equal(t, grp, p.Group)
		require.Equal(t, "subgroup", p.Group.Name)
		require.Equal(t, "subgroup description", p.Group.Desc)
	})

	t.Run("CmdGroup supports hierarchical nesting via SubGroup and WithParent", func(t *testing.T) {
		root := pipellel.NewGroup("root", "root group")
		child := root.SubGroup("child", "child group")
		require.Equal(t, root, child.Parent)
		require.Equal(t, "child", child.Name)

		grandchild := pipellel.NewGroup("grandchild", "grandchild group").WithParent(child)
		require.Equal(t, child, grandchild.Parent)
	})

	t.Run("WithCmd configures custom CLI command name", func(t *testing.T) {
		hub := pipellel.NewHub()
		p1 := hub.Pipe("pipe-id", nil)
		require.Equal(t, "pipe-id", p1.Command())

		p2 := hub.Pipe("pipe-id-2", nil).WithCmd("custom-cmd")
		require.Equal(t, "custom-cmd", p2.Command())
	})

	t.Run("DependsOn accepts direct *Pipe references", func(t *testing.T) {
		hub := pipellel.NewHub()
		var order []string
		var mu sync.Mutex

		p1 := hub.Pipe("step1", func(ctx context.Context, r *execllel.Runner) error {
			mu.Lock()
			order = append(order, "step1")
			mu.Unlock()
			return nil
		})

		p2 := hub.Pipe("step2", func(ctx context.Context, r *execllel.Runner) error {
			mu.Lock()
			order = append(order, "step2")
			mu.Unlock()
			return nil
		}).DependsOn(p1)

		err := hub.Run(t.Context(), pipellel.Options{Target: p2.Name})
		require.NoError(t, err)

		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, []string{"step1", "step2"}, order)
	})

	t.Run("Pipes registers a composite meta-pipeline without a body", func(t *testing.T) {
		hub := pipellel.NewHub()
		var ranClean, ranBuild bool

		clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {
			ranClean = true
		})
		build := hub.PipeV("build", func(ctx context.Context, r *execllel.Runner) {
			ranBuild = true
		})

		meta := hub.Pipes("all", clean, build).WithDesc("run all")
		require.Nil(t, meta.Run)
		require.Equal(t, "run all", meta.Description)
		require.Equal(t, []string{"clean", "build"}, meta.Deps)

		err := meta.Execute(t.Context())
		require.NoError(t, err)
		require.True(t, ranClean)
		require.True(t, ranBuild)
	})

	t.Run("Pipe with nil run body succeeds as a pure dependency aggregator", func(t *testing.T) {
		hub := pipellel.NewHub()
		ranDep := false

		dep := hub.PipeV("dep", func(ctx context.Context, r *execllel.Runner) {
			ranDep = true
		})

		agg := hub.Pipe("agg", nil).DependsOn(dep)
		require.Equal(t, "agg", agg.Description)

		err := agg.Execute(t.Context())
		require.NoError(t, err)
		require.True(t, ranDep)
	})

	t.Run("PipeV executes void function successfully", func(t *testing.T) {
		hub := pipellel.NewHub()
		executed := false

		p := hub.PipeV("void-task", func(ctx context.Context, r *execllel.Runner) {
			executed = true
		})

		err := p.Execute(t.Context())
		require.NoError(t, err)
		require.True(t, executed)
	})

	t.Run("SkipDeps executes target pipeline without running its dependencies", func(t *testing.T) {
		hub := pipellel.NewHub()
		var ranDep, ranTarget bool

		dep := hub.PipeV("upstream", func(ctx context.Context, r *execllel.Runner) {
			ranDep = true
		})

		target := hub.PipeV("target", func(ctx context.Context, r *execllel.Runner) {
			ranTarget = true
		}).DependsOn(dep)

		err := hub.Run(t.Context(), pipellel.Options{
			Target:   target.Name,
			SkipDeps: true,
		})
		require.NoError(t, err)
		require.False(t, ranDep, "upstream dependency must not run when SkipDeps is true")
		require.True(t, ranTarget, "target must run when SkipDeps is true")
	})

	t.Run("SkipDeps with composite pipe executes child targets without their upstream dependencies", func(t *testing.T) {
		hub := pipellel.NewHub()
		var ranBase, ranT1, ranT2 bool

		base := hub.PipeV("base", func(ctx context.Context, r *execllel.Runner) {
			ranBase = true
		})

		t1 := hub.PipeV("t1", func(ctx context.Context, r *execllel.Runner) {
			ranT1 = true
		}).DependsOn(base)

		t2 := hub.PipeV("t2", func(ctx context.Context, r *execllel.Runner) {
			ranT2 = true
		}).DependsOn(base)

		all := hub.Pipes("all", t1, t2)

		err := hub.Run(t.Context(), pipellel.Options{
			Target:   all.Name,
			SkipDeps: true,
		})
		require.NoError(t, err)
		require.False(t, ranBase, "base dependency must not run when SkipDeps is true")
		require.True(t, ranT1, "child target t1 must run")
		require.True(t, ranT2, "child target t2 must run")
	})

	t.Run("PipeV recovers panic as error", func(t *testing.T) {
		hub := pipellel.NewHub()

		p := hub.PipeV("failing-void", func(ctx context.Context, r *execllel.Runner) {
			panic(fmt.Errorf("synthetic must error"))
		})

		err := hub.Run(t.Context(), pipellel.Options{Target: p.Name})
		require.Error(t, err)
		require.Contains(t, err.Error(), "synthetic must error")
	})

	t.Run("Fails if target unknown", func(t *testing.T) {
		hub := pipellel.NewHub()
		err := hub.Run(t.Context(), pipellel.Options{Target: "unknown"})
		require.Error(t, err)
		require.Contains(t, err.Error(), "unknown pipeline")
	})

	t.Run("Fails if target is empty in Options", func(t *testing.T) {
		hub := pipellel.NewHub()
		err := hub.Run(t.Context(), pipellel.Options{})
		require.Error(t, err)
		require.Contains(t, err.Error(), "target pipeline is required in Options")
	})

	t.Run("Without fail-fast: independent branches finish and running pipe is not stopped", func(t *testing.T) {
		hub := pipellel.NewHub()
		var mu sync.Mutex
		var executed []string
		record := func(name string) {
			mu.Lock()
			executed = append(executed, name)
			mu.Unlock()
		}

		clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {
			record("clean")
		})

		// Branch 1: Fails
		failedBranch := hub.Pipe("failed-pipe", func(ctx context.Context, r *execllel.Runner) error {
			record("failed-pipe-started")
			time.Sleep(10 * time.Millisecond)
			record("failed-pipe-finished")
			return fmt.Errorf("intentional failure")
		}).DependsOn(clean)

		// Dependent on Branch 1: Should NOT run because failedBranch failed
		dependentOnFailed := hub.PipeV("dependent-pipe", func(ctx context.Context, r *execllel.Runner) {
			record("dependent-pipe")
		}).DependsOn(failedBranch)

		// Branch 2: Independent of failedBranch! Should start, run, and finish to completion!
		independentBranch := hub.PipeV("independent-pipe", func(ctx context.Context, r *execllel.Runner) {
			record("independent-pipe-started")
			time.Sleep(25 * time.Millisecond)
			record("independent-pipe-finished")
		}).DependsOn(clean)

		// Target depends on both
		hub.PipeV("master-target", func(ctx context.Context, r *execllel.Runner) {
			record("master-target")
		}).DependsOn(dependentOnFailed, independentBranch)

		err := hub.Run(t.Context(), pipellel.Options{Target: "master-target", FailFast: false})
		require.Error(t, err)

		mu.Lock()
		defer mu.Unlock()
		// Clean ran
		require.Contains(t, executed, "clean")
		// Failed pipe ran to its natural finish
		require.Contains(t, executed, "failed-pipe-started")
		require.Contains(t, executed, "failed-pipe-finished")
		// Independent pipe ran to its natural finish
		require.Contains(t, executed, "independent-pipe-started")
		require.Contains(t, executed, "independent-pipe-finished")
		// Dependent pipe never started
		require.NotContains(t, executed, "dependent-pipe")
		// Master target never started
		require.NotContains(t, executed, "master-target")
	})

	t.Run("With fail-fast: halts unstarted pipes but lets running pipe finish", func(t *testing.T) {
		hub := pipellel.NewHub()
		var mu sync.Mutex
		var executed []string
		record := func(name string) {
			mu.Lock()
			executed = append(executed, name)
			mu.Unlock()
		}

		clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {
			record("clean")
		})

		fastFailPipe := hub.Pipe("fast-fail", func(ctx context.Context, r *execllel.Runner) error {
			record("fast-fail-started")
			time.Sleep(5 * time.Millisecond)
			record("fast-fail-finished")
			return fmt.Errorf("fast failure")
		}).DependsOn(clean)

		runningPipe := hub.PipeV("running-pipe", func(ctx context.Context, r *execllel.Runner) {
			record("running-pipe-started")
			time.Sleep(20 * time.Millisecond)
			record("running-pipe-finished")
		}).DependsOn(clean)

		// Downstream pipe that depends on fastFailPipe
		queuedPipe := hub.PipeV("queued-pipe", func(ctx context.Context, r *execllel.Runner) {
			record("queued-pipe")
		}).DependsOn(fastFailPipe)

		hub.PipeV("master", func(ctx context.Context, r *execllel.Runner) {
			record("master")
		}).DependsOn(runningPipe, queuedPipe)

		err := hub.Run(t.Context(), pipellel.Options{Target: "master", FailFast: true})
		require.Error(t, err)

		mu.Lock()
		defer mu.Unlock()
		require.Contains(t, executed, "clean")
		require.Contains(t, executed, "fast-fail-started")
		require.Contains(t, executed, "fast-fail-finished")
		// Running pipe started concurrently and was NOT stopped; finished naturally!
		require.Contains(t, executed, "running-pipe-started")
		require.Contains(t, executed, "running-pipe-finished")
		// Downstream unstarted pipes never started
		require.NotContains(t, executed, "queued-pipe")
		require.NotContains(t, executed, "master")
	})
}
