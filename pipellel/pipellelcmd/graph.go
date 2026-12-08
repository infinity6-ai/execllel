package pipellelcmd

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/spf13/cobra"
)

func newLlelCommand(hub *pipellel.Hub) *cobra.Command {
	llelCmd := &cobra.Command{
		Use:   "llel",
		Short: "Pipeline engine utilities and introspection",
	}

	var format string

	graphCmd := &cobra.Command{
		Use:   "graph [target]",
		Short: "Render the pipeline dependency graph",
		Long:  "Render the DAG dependency tree for the entire pipeline or a specific target in tree, mermaid, or dot format.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := ""
			if len(args) > 0 {
				target = args[0]
			}
			return RenderGraph(cmd.OutOrStdout(), hub, target, format)
		},
	}

	graphCmd.Flags().StringVarP(&format, "format", "f", "tree", "Output format (tree, mermaid, dot)")

	llelCmd.AddCommand(graphCmd)
	return llelCmd
}

// RenderGraph renders the DAG dependencies to the specified writer in the chosen format.
func RenderGraph(w io.Writer, hub *pipellel.Hub, target, format string) error {
	var roots []string

	if target != "" {
		if _, ok := hub.Get(target); !ok {
			return fmt.Errorf("target pipeline %q not found", target)
		}
		roots = []string{target}
	} else {
		roots = findRoots(hub)
	}

	switch strings.ToLower(format) {
	case "mermaid":
		renderMermaid(w, hub, roots)
	case "dot":
		renderDot(w, hub, roots)
	case "tree", "text", "":
		for i, root := range roots {
			if i > 0 {
				fmt.Fprintln(w)
			}
			renderTree(w, hub, root)
		}
	default:
		return fmt.Errorf("unknown graph format %q (supported: tree, mermaid, dot)", format)
	}

	return nil
}

func findRoots(hub *pipellel.Hub) []string {
	pipes := hub.All()
	isDep := make(map[string]bool)

	for _, p := range pipes {
		for _, dep := range p.Deps {
			isDep[dep] = true
		}
	}

	var roots []string
	var hasAll bool

	for _, p := range pipes {
		if !isDep[p.Name] {
			if p.Name == "all" {
				hasAll = true
			} else {
				roots = append(roots, p.Name)
			}
		}
	}

	sort.Strings(roots)

	// Prefer "all" as the primary root if present
	if hasAll {
		roots = append([]string{"all"}, roots...)
	}

	if len(roots) == 0 {
		for _, p := range pipes {
			roots = append(roots, p.Name)
		}
		sort.Strings(roots)
	}

	return roots
}

func renderTree(w io.Writer, hub *pipellel.Hub, rootName string) {
	fmt.Fprintln(w, rootName)
	visited := make(map[string]bool)
	visited[rootName] = true

	pipe, ok := hub.Get(rootName)
	if !ok {
		return
	}

	for i, dep := range pipe.Deps {
		isLast := i == len(pipe.Deps)-1
		printTreeNode(w, hub, dep, "", isLast, visited)
	}
}

func printTreeNode(w io.Writer, hub *pipellel.Hub, name, prefix string, isLast bool, visited map[string]bool) {
	connector := "├── "
	if isLast {
		connector = "└── "
	}

	pipe, ok := hub.Get(name)
	if !ok {
		fmt.Fprintf(w, "%s%s%s (missing)\n", prefix, connector, name)
		return
	}

	if visited[name] {
		if len(pipe.Deps) > 0 {
			fmt.Fprintf(w, "%s%s%s (*)\n", prefix, connector, name)
			return
		}
		fmt.Fprintf(w, "%s%s%s\n", prefix, connector, name)
		return
	}

	fmt.Fprintf(w, "%s%s%s\n", prefix, connector, name)
	visited[name] = true

	nextPrefix := prefix
	if isLast {
		nextPrefix += "    "
	} else {
		nextPrefix += "│   "
	}

	for i, dep := range pipe.Deps {
		printTreeNode(w, hub, dep, nextPrefix, i == len(pipe.Deps)-1, visited)
	}
}

func renderMermaid(w io.Writer, hub *pipellel.Hub, roots []string) {
	fmt.Fprintln(w, "graph TD")
	visited := make(map[string]bool)

	var printEdges func(name string)
	printEdges = func(name string) {
		if visited[name] {
			return
		}
		visited[name] = true

		pipe, ok := hub.Get(name)
		if !ok {
			return
		}

		for _, dep := range pipe.Deps {
			fmt.Fprintf(w, "    %s --> %s\n", name, dep)
			printEdges(dep)
		}
	}

	for _, root := range roots {
		printEdges(root)
	}
}

func renderDot(w io.Writer, hub *pipellel.Hub, roots []string) {
	fmt.Fprintln(w, "digraph {")
	visited := make(map[string]bool)

	var printEdges func(name string)
	printEdges = func(name string) {
		if visited[name] {
			return
		}
		visited[name] = true

		pipe, ok := hub.Get(name)
		if !ok {
			return
		}

		for _, dep := range pipe.Deps {
			fmt.Fprintf(w, "  %q -> %q;\n", name, dep)
			printEdges(dep)
		}
	}

	for _, root := range roots {
		printEdges(root)
	}
	fmt.Fprintln(w, "}")
}
