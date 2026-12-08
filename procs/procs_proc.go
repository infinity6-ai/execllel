package procs

import (
	"fmt"
	"strings"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
)

// EnvProc is the environment variable used by execllel to trigger virtual proc execution in child processes.
const EnvProc = execpool.EnvProc

// Proc represents a registered virtual program.
type Proc struct {
	// Name is the unique identifier for the virtual program (e.g. "shs/os/mkdir.llel").
	Name string

	// Run is the execution function for this virtual program.
	Run func() error
}

// String returns the virtual program's identifier.
func (p *Proc) String() string {
	return p.Name
}

// Command returns an unsubmitted execpool.Command configured to invoke this virtual program.
// If any argument starts with "id:", it is recognized as the command ID.
func (p *Proc) Command(args ...string) execpool.Command {
	var id string
	var cleanArgs []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "id:") {
			id = arg
		} else {
			cleanArgs = append(cleanArgs, arg)
		}
	}
	if id != "" {
		return execpool.Cmd(id, append([]string{p.Name}, cleanArgs...)...)
	}
	return execpool.Cmd(p.Name, args...)
}

// Cmd submits this virtual program to the runner and returns the Job handle.
// If any argument starts with "id:", it is recognized as the command ID.
func (p *Proc) Cmd(r *execllel.Runner, args ...string) *execpool.Job {
	var id string
	var cleanArgs []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "id:") {
			id = arg
		} else {
			cleanArgs = append(cleanArgs, arg)
		}
	}
	if id != "" {
		return r.Cmd(id, append([]string{p.Name}, cleanArgs...)...)
	}
	return r.Cmd(p.Name, args...)
}

// Args returns the command invocation slice with the proc name as the first element:
// []string{p.Name, args...}
func (p *Proc) Args(args ...string) []string {
	return append([]string{p.Name}, args...)
}

// Exec executes the virtual program directly in-process.
func (p *Proc) Exec() error {
	if p.Run != nil {
		return p.Run()
	}
	return fmt.Errorf("proc %s has nil execution function", p.Name)
}
