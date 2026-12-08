package procs

import (
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/must"
)

// EnvProc is the environment variable used by execllel to trigger virtual proc execution in child processes.
const EnvProc = execpool.EnvProc

// MainFunc defines the entry point function for a virtual program.
type MainFunc func() error

// MainFuncV defines the entry point function for a void virtual program.
// Any panic is automatically recovered and treated as an execution error.
type MainFuncV func()

// Proc represents a registered virtual program.
type Proc struct {
	// Name is the unique identifier for the virtual program (e.g. "llels/os/mkdir.llel").
	Name string

	// Aliases are optional additional names that resolve to this virtual program.
	Aliases []string

	// Run is the execution function receiving command-line arguments (excluding program name).
	Run func(args ...string) error

	// RunV is an optional void execution function. Any panic is recovered and treated as an error.
	RunV func(args ...string)

	// Main is an optional parameterless main function (reads os.Args[1:] via os.Args).
	Main func() error

	// MainV is an optional void parameterless main function.
	MainV func()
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

// Exec executes the virtual program directly in-process with the given arguments.
func (p *Proc) Exec(args ...string) error {
	if p.Run != nil {
		return p.Run(args...)
	}
	return fmt.Errorf("proc %s has nil execution function", p.Name)
}

// Registry manages registered virtual programs with thread-safe access.
type Registry struct {
	mu    sync.RWMutex
	procs map[string]*Proc
}

// NewRegistry creates a new independent Registry.
func NewRegistry() *Registry {
	return &Registry{
		procs: make(map[string]*Proc),
	}
}

// Register registers a Proc in the registry.
// It panics if p is nil, has an empty Name, has no execution function, or if the Name is already registered.
func (r *Registry) Register(p *Proc) *Proc {
	if p == nil {
		panic("procs: cannot register nil Proc")
	}
	if p.Name == "" {
		panic("procs: Proc name cannot be empty")
	}
	if p.Run == nil && p.RunV == nil && p.Main == nil && p.MainV == nil {
		panic("procs: Proc main func cannot be nil")
	}

	// Normalize execution to p.Run
	if p.Run == nil {
		if p.RunV != nil {
			p.Run = func(args ...string) (err error) {
				defer func() {
					if rec := recover(); rec != nil {
						if e, ok := rec.(error); ok {
							err = e
						} else {
							err = fmt.Errorf("%v", rec)
						}
					}
				}()
				p.RunV(args...)
				return nil
			}
		} else if p.Main != nil {
			p.Run = func(args ...string) error {
				return p.Main()
			}
		} else if p.MainV != nil {
			p.Run = func(args ...string) (err error) {
				defer func() {
					if rec := recover(); rec != nil {
						if e, ok := rec.(error); ok {
							err = e
						} else {
							err = fmt.Errorf("%v", rec)
						}
					}
				}()
				p.MainV()
				return nil
			}
		}
	}

	if p.Main == nil {
		p.Main = func() error {
			return p.Run(os.Args[1:]...)
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.procs[p.Name]; exists {
		panic(fmt.Sprintf("procs: %q is already registered", p.Name))
	}
	r.procs[p.Name] = p

	for _, alias := range p.Aliases {
		if alias != "" && alias != p.Name {
			aliasProc := &Proc{
				Name:  alias,
				Run:   p.Run,
				RunV:  p.RunV,
				Main:  p.Main,
				MainV: p.MainV,
			}
			r.procs[alias] = aliasProc
		}
	}

	return p
}

// New creates and registers a Proc in one step.
func (r *Registry) New(name string, main MainFunc) *Proc {
	return r.Register(&Proc{Name: name, Main: main})
}

// NewV creates and registers a void virtual program in one step.
func (r *Registry) NewV(name string, mainV MainFuncV) *Proc {
	if mainV == nil {
		panic("procs: Proc main func cannot be nil")
	}
	return r.Register(&Proc{Name: name, MainV: mainV})
}

// Get looks up a Proc by name.
func (r *Registry) Get(name string) (*Proc, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.procs[name]
	return p, ok
}

// HasProc implements execpool.ProcResolver.
func (r *Registry) HasProc(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.procs[name]
	return ok
}

// Has checks if a Proc with the given name is registered.
func (r *Registry) Has(name string) bool {
	return r.HasProc(name)
}

// All returns a slice containing all registered Procs.
func (r *Registry) All() []*Proc {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := make([]*Proc, 0, len(r.procs))
	for _, p := range r.procs {
		list = append(list, p)
	}
	return list
}

// Reset clears all registered Procs from the registry.
func (r *Registry) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.procs = make(map[string]*Proc)
}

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
func New(name string, main MainFunc) *Proc {
	return defaultRegistry.New(name, main)
}

// NewV creates and registers a new void virtual program in the default registry.
func NewV(name string, mainV MainFuncV) *Proc {
	return defaultRegistry.NewV(name, mainV)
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
// If so, it unsets the environment trigger, executes the registered MainFunc,
// writes any error or panic stack trace to os.Stderr, and terminates the child process with an exit code:
//   - 0: Successful execution (MainFunc returned nil)
//   - 1: MainFunc returned an error (written to os.Stderr)
//   - 2: MainFunc panicked (stack trace written to os.Stderr)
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
		runErr = p.Exec(os.Args[1:]...)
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
