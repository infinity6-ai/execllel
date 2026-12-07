package plannedllel_test

import (
	"testing"

	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/plannedllel"
	"github.com/stretchr/testify/require"
)

func TestUnitPlannedllelDAG_ResolveDependencies(t *testing.T) {
	type testScenario struct {
		commands     []plannedllel.Command
		wantRoots    []string
		wantNodeDeps map[string][]string
		wantNodeDown map[string][]string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		dag, err := plannedllel.ResolveDAG(s.commands)
		require.NoError(t, err)
		require.NotNil(t, dag)

		var rootIDs []string
		for _, r := range dag.Roots {
			rootIDs = append(rootIDs, r.ID)
		}
		require.ElementsMatch(t, s.wantRoots, rootIDs)

		for id, expectedDeps := range s.wantNodeDeps {
			node, exists := dag.NodeByID[id]
			require.True(t, exists, "node %s must exist", id)
			require.ElementsMatch(t, expectedDeps, node.Dependencies, "node %s dependencies mismatch", id)
		}

		for id, expectedDown := range s.wantNodeDown {
			node, exists := dag.NodeByID[id]
			require.True(t, exists, "node %s must exist", id)
			require.ElementsMatch(t, expectedDown, node.Dependents, "node %s dependents mismatch", id)
		}
	}

	t.Run("Default sequential chaining when dependencies are omitted", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{Command: execpool.Command{ID: "step1", Cmd: []string{"echo", "1"}}},
				{Command: execpool.Command{ID: "step2", Cmd: []string{"echo", "2"}}},
				{Command: execpool.Command{ID: "step3", Cmd: []string{"echo", "3"}}},
			},
			wantRoots: []string{"step1"},
			wantNodeDeps: map[string][]string{
				"step1": {},
				"step2": {"step1"},
				"step3": {"step2"},
			},
			wantNodeDown: map[string][]string{
				"step1": {"step2"},
				"step2": {"step3"},
				"step3": {},
			},
		})
	})

	t.Run("Independent roots with dash marker run concurrently from start", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{Command: execpool.Command{ID: "lint", Cmd: []string{"echo", "lint"}}},
				{
					Command:      execpool.Command{ID: "unit", Cmd: []string{"echo", "unit"}},
					Dependencies: []string{"-"},
				},
				{
					Command:      execpool.Command{ID: "web", Cmd: []string{"echo", "web"}},
					Dependencies: []string{"-"},
				},
			},
			wantRoots: []string{"lint", "unit", "web"},
			wantNodeDeps: map[string][]string{
				"lint": {},
				"unit": {},
				"web":  {},
			},
			wantNodeDown: map[string][]string{
				"lint": {},
				"unit": {},
				"web":  {},
			},
		})
	})

	t.Run("Empty slice is treated as independent root", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{Command: execpool.Command{ID: "a", Cmd: []string{"echo", "a"}}},
				{
					Command:      execpool.Command{ID: "b", Cmd: []string{"echo", "b"}},
					Dependencies: []string{},
				},
			},
			wantRoots: []string{"a", "b"},
			wantNodeDeps: map[string][]string{
				"a": {},
				"b": {},
			},
		})
	})

	t.Run("Auto assigns deterministic IDs when omitted and chains defaults", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{Command: execpool.Command{Cmd: []string{"echo", "first"}}},
				{Command: execpool.Command{Cmd: []string{"echo", "second"}}},
				{Command: execpool.Command{Cmd: []string{"echo", "third"}}},
			},
			wantRoots: []string{"0"},
			wantNodeDeps: map[string][]string{
				"0": {},
				"1": {"0"},
				"2": {"1"},
			},
			wantNodeDown: map[string][]string{
				"0": {"1"},
				"1": {"2"},
				"2": {},
			},
		})
	})

	t.Run("Diamond fork-join graph resolves all edges properly", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{Command: execpool.Command{ID: "setup", Cmd: []string{"echo", "setup"}}},
				{Command: execpool.Command{ID: "build-fe", Cmd: []string{"echo", "fe"}}},
				{
					Command:      execpool.Command{ID: "build-be", Cmd: []string{"echo", "be"}},
					Dependencies: []string{"setup"},
				},
				{
					Command:      execpool.Command{ID: "deploy", Cmd: []string{"echo", "deploy"}},
					Dependencies: []string{"build-fe", "build-be"},
				},
			},
			wantRoots: []string{"setup"},
			wantNodeDeps: map[string][]string{
				"setup":    {},
				"build-fe": {"setup"},
				"build-be": {"setup"},
				"deploy":   {"build-fe", "build-be"},
			},
			wantNodeDown: map[string][]string{
				"setup":    {"build-fe", "build-be"},
				"build-fe": {"deploy"},
				"build-be": {"deploy"},
				"deploy":   {},
			},
		})
	})

	t.Run("Empty plan resolves to empty valid DAG", func(t *testing.T) {
		check(t, testScenario{
			commands:     []plannedllel.Command{},
			wantRoots:    []string{},
			wantNodeDeps: map[string][]string{},
			wantNodeDown: map[string][]string{},
		})
	})
}

func TestUnitPlannedllelDAG_ValidationErrors(t *testing.T) {
	type testScenario struct {
		commands    []plannedllel.Command
		wantErrIs   error
		errContains string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		dag, err := plannedllel.ResolveDAG(s.commands)
		require.Nil(t, dag)
		require.Error(t, err)
		require.ErrorIs(t, err, s.wantErrIs)
		if s.errContains != "" {
			require.Contains(t, err.Error(), s.errContains)
		}
	}

	t.Run("Rejects duplicate command IDs", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{Command: execpool.Command{ID: "dup-id", Cmd: []string{"echo", "1"}}},
				{Command: execpool.Command{ID: "dup-id", Cmd: []string{"echo", "2"}}},
			},
			wantErrIs:   plannedllel.ErrDuplicateCommandID,
			errContains: "dup-id",
		})
	})

	t.Run("Rejects unknown dependency references", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{
					Command:      execpool.Command{ID: "task1", Cmd: []string{"echo", "1"}},
					Dependencies: []string{"nonexistent-dep"},
				},
			},
			wantErrIs:   plannedllel.ErrDependencyNotFound,
			errContains: "nonexistent-dep",
		})
	})

	t.Run("Rejects self-referential dependencies", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{
					Command:      execpool.Command{ID: "self-loop", Cmd: []string{"echo", "1"}},
					Dependencies: []string{"self-loop"},
				},
			},
			wantErrIs:   plannedllel.ErrSelfDependency,
			errContains: "self-loop",
		})
	})

	t.Run("Rejects direct cycle A -> B -> A", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{
					Command:      execpool.Command{ID: "nodeA", Cmd: []string{"echo", "A"}},
					Dependencies: []string{"nodeB"},
				},
				{
					Command:      execpool.Command{ID: "nodeB", Cmd: []string{"echo", "B"}},
					Dependencies: []string{"nodeA"},
				},
			},
			wantErrIs:   plannedllel.ErrCircularDependency,
			errContains: "nodeA",
		})
	})

	t.Run("Rejects indirect multi-node cycle A -> B -> C -> A", func(t *testing.T) {
		check(t, testScenario{
			commands: []plannedllel.Command{
				{
					Command:      execpool.Command{ID: "c1", Cmd: []string{"echo", "1"}},
					Dependencies: []string{"c3"},
				},
				{
					Command:      execpool.Command{ID: "c2", Cmd: []string{"echo", "2"}},
					Dependencies: []string{"c1"},
				},
				{
					Command:      execpool.Command{ID: "c3", Cmd: []string{"echo", "3"}},
					Dependencies: []string{"c2"},
				},
			},
			wantErrIs:   plannedllel.ErrCircularDependency,
			errContains: "circular dependency detected",
		})
	})
}
