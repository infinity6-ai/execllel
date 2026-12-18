# execllel

[![Go Reference](https://pkg.go.dev/badge/github.com/infinity6-ai/execllel.svg)](https://pkg.go.dev/github.com/infinity6-ai/execllel)
[![Release](https://img.shields.io/github/v/release/infinity6-ai/execllel?include_prereleases&style=flat-square)](https://github.com/infinity6-ai/execllel/releases)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg?style=flat-square)](LICENSE.md)

`execllel` is a lightweight, high-performance Go library and CLI tool for orchestrating parallel and DAG-dependent process execution with real-time streaming, process group signal handling, task planning, and built-in self-updating.

---

## Features

- **Parallel Process Pool (`execllel`)**: Execute concurrent processes with bounded worker pools, timeout enforcement, process group isolation (SIGTERM/SIGKILL), and color-coded streaming standard I/O.
- **Declarative DAG Execution (`plannedllel`)**: Define multi-step pipelines as directed acyclic graphs with dependency resolution, automatic chaining, cycle detection, cascading skip rules, and fast-fail semantics.
- **Embedded Task Runner (`pipellel`)**: Build self-contained Go-native build tools with typed DAGs, concurrency limits, and automatic Cobra CLI subcommand generation.
- **CGO-Free & Static Binaries**: Precompiled, zero-dependency static executables for Linux (amd64/arm64), macOS (Apple Silicon/Intel), and Windows.
- **Built-in Self-Update**: One-command in-place atomic updates (`execllel update do`) via GitHub Pages without GitHub API rate limits or external dependencies.

---

## Installation

### Shell Script (Recommended)

Install the latest stable release to `/usr/local/bin` (or `~/.local/bin`):

```bash
curl -sSL https://raw.githubusercontent.com/infinity6-ai/execllel/main/install.sh | bash
```

To install the bleeding-edge build from the `edge` channel:

```bash
curl -sSL https://raw.githubusercontent.com/infinity6-ai/execllel/main/install.sh | CHANNEL=edge bash
```

Custom installation directory:

```bash
curl -sSL https://raw.githubusercontent.com/infinity6-ai/execllel/main/install.sh | BIN_DIR=$HOME/bin bash
```

### Precompiled Binaries

Download standalone `.tar.gz` archives, Base64 payloads, or SHA-256 checksums directly from GitHub Releases:

| Platform | Architecture | Channel: `latest` | Channel: `edge` |
|---|---|---|---|
| **Linux** | `amd64` | [Download](https://github.com/infinity6-ai/execllel/releases/latest/download/execllel-linux-amd64.tar.gz) | [Download](https://github.com/infinity6-ai/execllel/releases/download/edge/execllel-linux-amd64.tar.gz) |
| **Linux** | `arm64` | [Download](https://github.com/infinity6-ai/execllel/releases/latest/download/execllel-linux-arm64.tar.gz) | [Download](https://github.com/infinity6-ai/execllel/releases/download/edge/execllel-linux-arm64.tar.gz) |
| **macOS** | Apple Silicon (`arm64`) | [Download](https://github.com/infinity6-ai/execllel/releases/latest/download/execllel-darwin-arm64.tar.gz) | [Download](https://github.com/infinity6-ai/execllel/releases/download/edge/execllel-darwin-arm64.tar.gz) |
| **macOS** | Intel (`amd64`) | [Download](https://github.com/infinity6-ai/execllel/releases/latest/download/execllel-darwin-amd64.tar.gz) | [Download](https://github.com/infinity6-ai/execllel/releases/download/edge/execllel-darwin-amd64.tar.gz) |
| **Windows** | `amd64` | [Download](https://github.com/infinity6-ai/execllel/releases/latest/download/execllel-windows-amd64.exe.tar.gz) | [Download](https://github.com/infinity6-ai/execllel/releases/download/edge/execllel-windows-amd64.exe.tar.gz) |

### Via Go

```bash
go install github.com/infinity6-ai/execllel@latest
```

---

## Shell Autocompletion

Enable tab autocompletion for subcommands, flags, and parameters in your shell:

### Bash

To load completions in the current session:

```bash
source <(execllel completion bash)
```

To load completions automatically on shell startup, add to your `~/.bashrc`:

```bash
echo 'source <(execllel completion bash)' >> ~/.bashrc
```

### Zsh

To load completions in the current session:

```zsh
source <(execllel completion zsh)
```

To load completions automatically on shell startup, add to your `~/.zshrc`:

```zsh
echo 'source <(execllel completion zsh)' >> ~/.zshrc
```

*(Note: If compsys is not yet initialized in your `~/.zshrc`, run `autoload -U compinit; compinit` once beforehand).*

### Fish

To load completions permanently:

```fish
execllel completion fish > ~/.config/fish/completions/execllel.fish
```

### PowerShell

Add to your `$PROFILE`:

```powershell
execllel completion powershell | Out-String | Invoke-Expression
```

---

## Self-Update

Keep `execllel` up to date with built-in commands:

```bash
# Check if a new version is available
execllel update check

# Check edge channel
execllel update check --edge

# Apply update to latest stable release
execllel update do

# Switch/update to bleeding-edge build
execllel update do --edge

# Force re-download even if already on the latest version
execllel update do --force
```

---

## CLI Usage

### Running an Execution Plan (`execllel run`)

Execute structured DAG execution plans defined in JSON:

```bash
execllel run pipeline.json
```

Or piped via stdin:

```bash
cat pipeline.json | execllel run -
```

Example `pipeline.json`:
```json
{
  "concurrency": 4,
  "fast_fail": true,
  "steps": [
    {
      "id": "lint",
      "cmd": ["golangci-lint", "run"]
    },
    {
      "id": "test",
      "cmd": ["go", "test", "./..."]
    },
    {
      "id": "build",
      "depends_on": ["lint", "test"],
      "cmd": ["go", "build", "-o", "bin/app", "."]
    }
  ]
}
```

Key flags:
- `-j, --max-procs <int>`: Maximum number of parallel processes (default: host CPUs).
- `--fast-fail`: Abort pending steps immediately if any step fails.
- `--results <dest>`: Output JSON results (`:stdout`, `:stderr`, or file path).
- `--with-capture-prefix`: Stream process stdout/stderr prefixed with command IDs.

### Running a Parallel Command Pool (`execllel pool`)

Execute a command concurrently across lines of input (similar to `GNU parallel` or `xargs -P`):

```bash
echo -e "service-a\nservice-b\nservice-c" | execllel pool -j 3 -- echo "Building :execllel..."
```

---

## Go Library Usage

Add `execllel` to your module:

```bash
go get github.com/infinity6-ai/execllel
```

### Basic Concurrent Execution

```go
package main

import (
	"context"
	"fmt"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/procpool"
)

func main() {
	ctx := context.Background()
	runner := execllel.New(ctx, execllel.Options{
		ProcPool:       procpool.New(4),
		PrefixedOutput: true,
	})
	defer runner.Close()

	// Submit jobs
	job1 := runner.Cmd("id:task-1", "echo", "First task running")
	job2 := runner.Cmd("id:task-2", "echo", "Second task running")

	// Wait for all jobs to complete
	if err := runner.Wait(); err != nil {
		panic(err)
	}

	fmt.Println("Job 1 exit code:", *job1.Result().ExitCode)
	fmt.Println("Job 2 exit code:", *job2.Result().ExitCode)
}
```

### Embedded Task Runner (`pipellel`)

Build task runners with dependency DAGs directly in Go:

```go
hub := pipellel.NewHub()

clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {
    r.Cmd("rm", "-rf", "target/").MustWait()
})

test := hub.PipeV("test", func(ctx context.Context, r *execllel.Runner) {
    r.Cmd("go", "test", "./...").MustWait()
})

build := hub.PipeV("build", func(ctx context.Context, r *execllel.Runner) {
    r.Cmd("go", "build", "-o", "bin/app", ".").MustWait()
}).DependsOn(clean, test)

// Generate CLI command tree with Cobra
rootCmd := pipellelcmd.New(hub, pipellelcmd.Options{Use: "task"})
pipellelcmd.Execute(rootCmd)
```

---

## Repository Build & Release Tool (`./build.sh`)

The repository includes a self-contained build tool powered by `pipellel`:

```bash
# Run unit tests and linter in parallel
./build.sh verify

# Cross-compile static CGO-free binaries for all 5 platforms
./build.sh compile

# Package distribution archives (.tar.gz, .base64.txt, .sha256.txt)
./build.sh dist

# Increment patch version (e.g. v0.0.4 -> v0.0.5)
./build.sh version-inc

# Full automated release lifecycle
# (check -> tag & push -> GitHub Releases latest & edge)
./build.sh release do

# Build and publish rolling edge pre-release with commit hash to GitHub Releases
./build.sh release edge

# Publish versioned release to GitHub Releases
./build.sh release github

# Check if release tag exists / does not exist
./build.sh release exists [tag]
./build.sh release not-exists [tag]

# Pre-flight release checks (clean working tree, synced upstream, tag absence)
./build.sh release check

# Drop release tags locally, on remote, and on GitHub Releases
./build.sh release drop <version>...
```

---

## License

Licensed under the Apache License, Version 2.0. See [LICENSE.md](LICENSE.md).
