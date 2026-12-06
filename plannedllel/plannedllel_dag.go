package plannedllel

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	// ErrDuplicateCommandID is returned when multiple commands in a plan share the same ID.
	ErrDuplicateCommandID = errors.New("duplicate command ID")

	// ErrDependencyNotFound is returned when a command depends on an ID that does not exist in the plan.
	ErrDependencyNotFound = errors.New("dependency not found")

	// ErrSelfDependency is returned when a command explicitly lists its own ID in its dependencies.
	ErrSelfDependency = errors.New("command cannot depend on itself")

	// ErrCircularDependency is returned when a cycle is detected in the dependency graph.
	ErrCircularDependency = errors.New("circular dependency detected")
)

// Node represents a vertex in the planned execution DAG.
type Node struct {
	Index        int
	ID           string
	Command      *Command
	Dependencies []string // Canonical resolved IDs that this node depends on
	Dependents   []string // IDs of downstream commands that depend on this node
}

// DAG represents a validated Directed Acyclic Graph of commands.
type DAG struct {
	Nodes    []*Node
	NodeByID map[string]*Node
	Roots    []*Node // Nodes with zero dependencies that can execute immediately
}

// ResolveDAG validates a slice of commands and expands all dependencies into a canonical DAG.
func ResolveDAG(commands []Command) (*DAG, error) {
	if len(commands) == 0 {
		return &DAG{
			Nodes:    []*Node{},
			NodeByID: make(map[string]*Node),
			Roots:    []*Node{},
		}, nil
	}

	nodes := make([]*Node, len(commands))
	nodeByID := make(map[string]*Node, len(commands))

	// Step 1: Normalize IDs and detect duplicate IDs
	for i := range commands {
		cmd := &commands[i]
		id := cmd.Command.ID
		if id == "" {
			id = strconv.Itoa(i)
			cmd.Command.ID = id
		}

		if _, exists := nodeByID[id]; exists {
			return nil, fmt.Errorf("%w: %q", ErrDuplicateCommandID, id)
		}

		node := &Node{
			Index:   i,
			ID:      id,
			Command: cmd,
		}
		nodes[i] = node
		nodeByID[id] = node
	}

	// Step 2: Expand dependencies according to resolution rules
	for i, node := range nodes {
		cmd := node.Command
		var resolvedDeps []string

		switch {
		case len(cmd.Dependencies) == 1 && cmd.Dependencies[0] == "-":
			// Explicit root marker ["-"]: no dependencies
			resolvedDeps = []string{}

		case cmd.Dependencies == nil:
			// Omitted dependencies: default sequential chain
			if i == 0 {
				resolvedDeps = []string{}
			} else {
				resolvedDeps = []string{nodes[i-1].ID}
			}

		case len(cmd.Dependencies) == 0:
			// Explicit empty slice []: no dependencies
			resolvedDeps = []string{}

		default:
			// Explicit named dependencies
			resolvedDeps = make([]string, 0, len(cmd.Dependencies))
			for _, depID := range cmd.Dependencies {
				if depID == "-" {
					continue // ignore "-" when mixed with explicit IDs
				}
				if depID == node.ID {
					return nil, fmt.Errorf("%w: command %q cannot depend on itself", ErrSelfDependency, node.ID)
				}
				resolvedDeps = append(resolvedDeps, depID)
			}
		}

		node.Dependencies = resolvedDeps
	}

	// Step 3: Validate reference integrity and connect downstream dependents
	for _, node := range nodes {
		for _, depID := range node.Dependencies {
			depNode, exists := nodeByID[depID]
			if !exists {
				return nil, fmt.Errorf("%w: command %q depends on unknown command %q", ErrDependencyNotFound, node.ID, depID)
			}
			depNode.Dependents = append(depNode.Dependents, node.ID)
		}
	}

	// Step 4: Cycle detection using Kahn's algorithm (Topological sort)
	inDegree := make(map[string]int, len(nodes))
	var queue []string

	for _, node := range nodes {
		inDegree[node.ID] = len(node.Dependencies)
		if len(node.Dependencies) == 0 {
			queue = append(queue, node.ID)
		}
	}

	visitedCount := 0
	for len(queue) > 0 {
		currID := queue[0]
		queue = queue[1:]
		visitedCount++

		currNode := nodeByID[currID]
		for _, depID := range currNode.Dependents {
			inDegree[depID]--
			if inDegree[depID] == 0 {
				queue = append(queue, depID)
			}
		}
	}

	if visitedCount != len(nodes) {
		cycleStr := findCyclePath(nodes, nodeByID, inDegree)
		return nil, fmt.Errorf("%w: %s", ErrCircularDependency, cycleStr)
	}

	// Step 5: Collect entry/root nodes
	var roots []*Node
	for _, node := range nodes {
		if len(node.Dependencies) == 0 {
			roots = append(roots, node)
		}
	}

	return &DAG{
		Nodes:    nodes,
		NodeByID: nodeByID,
		Roots:    roots,
	}, nil
}

// findCyclePath traces a cycle path among nodes with inDegree > 0 for informative error reporting.
func findCyclePath(nodes []*Node, nodeByID map[string]*Node, inDegree map[string]int) string {
	visited := make(map[string]bool)
	onStack := make(map[string]bool)
	var cycle []string

	var dfs func(id string) bool
	dfs = func(id string) bool {
		visited[id] = true
		onStack[id] = true
		cycle = append(cycle, id)

		node := nodeByID[id]
		for _, nextID := range node.Dependents {
			if inDegree[nextID] <= 0 {
				continue
			}
			if onStack[nextID] {
				cycle = append(cycle, nextID)
				return true
			}
			if !visited[nextID] {
				if dfs(nextID) {
					return true
				}
			}
		}

		onStack[id] = false
		cycle = cycle[:len(cycle)-1]
		return false
	}

	for _, node := range nodes {
		if inDegree[node.ID] > 0 && !visited[node.ID] {
			if dfs(node.ID) {
				// Trim cycle prefix before the start of the loop
				startID := cycle[len(cycle)-1]
				startIdx := 0
				for i, id := range cycle[:len(cycle)-1] {
					if id == startID {
						startIdx = i
						break
					}
				}
				return strings.Join(cycle[startIdx:], " -> ")
			}
		}
	}

	return "unresolved cycle"
}
