# execllel

[![Go Reference](https://pkg.go.dev/badge/github.com/infinity6-ai/execllel.svg)](https://pkg.go.dev/github.com/infinity6-ai/execllel)

`execllel` is a lightweight, high-performance Go library and CLI tool for orchestrating parallel and DAG-dependent process execution with real-time streaming, process group signal handling, and execution planning.

## Features

- **Parallel Process Pool (`execllel`):** Execute concurrent processes with bounded worker pools, timeout enforcement, process group isolation (SIGTERM/SIGKILL), and streaming standard I/O.
- **Declarative DAG Execution (`plannedllel`):** Define multi-step pipelines as directed acyclic graphs with dependency resolution, automatic chaining, cycle detection, cascading skip rules, and fast-fail semantics.
- **CLI Utilities:**
  - `execllel run <plan.json | ->`: Execute structured pipeline execution plans.
  - `execllel pool <inputs.txt | -> -- <cmd ...>`: Execute commands over input items in parallel (similar to GNU parallel / xargs -P).
  - `execllel version`: Print current component version (`v0.0.1`).

## Installation

```bash
go install github.com/infinity6-ai/execllel@latest
```

## CLI Usage

### Running an Execution Plan

```bash
execllel run pipeline.json
```

Or piped via stdin:

```bash
cat pipeline.json | execllel run -
```

Supported flags:
- `-j, --max-procs <int>`: Maximum number of parallel processes (default: unlimited).
- `-v, --verbose`: Display execution start/completion summaries to stderr.
- `--results <dest>`: Output JSON execution results (`:stdout`, `:stderr`, or file path).
- `--with-capture-prefix`: Stream process stdout and stderr prefixed with command IDs.
- `--fast-fail`: Stop scheduling pending commands immediately if any command fails.

### Running a Parallel Command Pool

```bash
echo -e "item1\nitem2\nitem3" | execllel pool -j 2 -- echo "Processing :execllel"
```

## Go Module Usage

Add to your `go.mod`:

```bash
go get github.com/infinity6-ai/execllel@v0.0.1
```

### Basic Parallel Execution

```go
package main

import (
	"context"
	"fmt"

	"github.com/infinity6-ai/execllel/execllel"
)

func main() {
	ctx := context.Background()
	m := execllel.New(execllel.WithMaxConcurrency(4))
	defer m.Close()

	fut, err := m.Push(ctx, execllel.Command{
		ID:  "task-1",
		Cmd: []string{"echo", "Hello from execllel"},
	})
	if err != nil {
		panic(err)
	}

	res := fut.Wait()
	fmt.Printf("Completed with status %s and exit code %d\n", res.Status, *res.ExitCode)
}
```

## License

Licensed under the Apache License, Version 2.0. See [LICENSE.md](LICENSE.md).
