package procs

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/must"
)

var (
	defaultRegistry = NewRegistry()
	exitFunc        = os.Exit
)

func init() {
	execpool.RegisterProcResolver(defaultRegistry)
}

// Register registers a virtual program Proc in the default registry.
func Register(p *Proc) *Proc {
	return defaultRegistry.Register(p)
}

// New creates and registers a new virtual program in the default registry.
func New(name string, run func() error) *Proc {
	return defaultRegistry.New(name, run)
}

// Get looks up a virtual program by name in the default registry.
func Get(name string) (*Proc, bool) {
	return defaultRegistry.Get(name)
}

// Has checks if a virtual program with the given name is registered in the default registry.
func Has(name string) bool {
	return defaultRegistry.Has(name)
}

// All returns all virtual programs registered in the default registry.
func All() []*Proc {
	return defaultRegistry.All()
}

// Reset clears the default registry (primarily for test isolation).
func Reset() {
	defaultRegistry.Reset()
}

// Init checks whether the current process was spawned as a virtual proc by execllel.
// If so, it unsets the environment trigger, executes the registered virtual proc,
// writes any error or panic stack trace to os.Stderr, and terminates the child process with an exit code:
//   - 0: Successful execution (Run returned nil)
//   - 1: Run returned an error (written to os.Stderr)
//   - 2: Run panicked (stack trace written to os.Stderr)
//   - 127: Specified proc was not found in the registry
//
// Init must be called at the very beginning of main() or TestMain():
//
//	func main() {
//	    if procs.Init() {
//	        return
//	    }
//	    // ... normal program logic
//	}
//
// Returns true if a virtual proc was executed, or false otherwise.
func Init() bool {
	procName := os.Getenv(EnvProc)
	if procName == "" {
		return false
	}

	must.Must(os.Unsetenv(EnvProc))

	p, ok := Get(procName)
	if !ok {
		fmt.Fprintf(os.Stderr, "execllel: proc %q not found in registry\n", procName)
		exitFunc(127)
		return true
	}

	var panicked bool
	var runErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				panicked = true
				fmt.Fprintf(os.Stderr, "execllel proc %q panic: %v\n\n%s\n", procName, r, debug.Stack())
				exitFunc(2)
			}
		}()
		runErr = p.Exec()
	}()

	if panicked {
		return true
	}

	if runErr != nil {
		fmt.Fprintf(os.Stderr, "execllel proc %q error: %v\n", procName, runErr)
		exitFunc(1)
		return true
	}

	exitFunc(0)
	return true
}
