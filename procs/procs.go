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
// It executes in its own isolated OS process with dedicated PID, process group,
// and physical OS file descriptors for standard I/O (os.Args, os.Stdout, os.Stderr).
type MainFunc func() error

// MainFuncV defines the entry point function for a void virtual program.
// Any panic (such as from Must or Check methods) is automatically recovered
// and treated as an execution error (exiting with code 1 instead of crashing with stack trace).
type MainFuncV func()

// Def defines a virtual program to register.
type Def struct {
	// Name is the unique identifier for the virtual program (e.g. "llels/os/mkdir.llel").
	Name string

	// Aliases are optional additional names that resolve to this virtual program.
	Aliases []string

	// Run is the execution function receiving command-line arguments (excluding program name).
	Run func(args ...string) error

	// RunV is a void execution function. Any panic is recovered and treated as an error.
	RunV func(args ...string)
}

// Proc represents a registered virtual program.
type Proc struct {
	Name string
	name string
	main MainFunc
	run  func(args ...string) error
}

// String returns the virtual program's identifier.
func (p *Proc) String() string {
	return p.Name
}

// Main returns the underlying MainFunc entrypoint.
func (p *Proc) Main() MainFunc {
	return p.main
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

// Run executes the virtual program directly in-process with the given arguments.
func (p *Proc) Run(args ...string) error {
	if p.run != nil {
		return p.run(args...)
	}
	if p.main != nil {
		return p.main()
	}
	return fmt.Errorf("proc %s has nil main function", p.Name)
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
// It panics if p is nil, has an empty name, has a nil MainFunc, or if the name is already registered.
func (r *Registry) Register(p *Proc) *Proc {
	if p == nil {
		panic("procs: cannot register nil Proc")
	}
	if p.Name == "" && p.name == "" {
		panic("procs: Proc name cannot be empty")
	}
	if p.Name == "" {
		p.Name = p.name
	}
	if p.name == "" {
		p.name = p.Name
	}
	if p.main == nil && p.run == nil {
		panic("procs: Proc main func cannot be nil")
	}
	if p.main == nil && p.run != nil {
		p.main = func() error {
			return p.run(os.Args[1:]...)
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.procs[p.name]; exists {
		panic(fmt.Sprintf("procs: %q is already registered", p.name))
	}
	r.procs[p.name] = p
	return p
}

// RegisterDef registers a virtual program from a Def specification.
func (r *Registry) RegisterDef(def Def) *Proc {
	if def.Name == "" {
		panic("procs: Def.Name cannot be empty")
	}
	if def.Run == nil && def.RunV == nil {
		panic(fmt.Sprintf("procs: Def %q must provide Run or RunV", def.Name))
	}

	runFn := def.Run
	if runFn == nil {
		runFn = func(args ...string) (err error) {
			defer func() {
				if rec := recover(); rec != nil {
					if e, ok := rec.(error); ok {
						err = e
					} else {
						err = fmt.Errorf("%v", rec)
					}
				}
			}()
			def.RunV(args...)
			return nil
		}
	}

	mainFn := func() error {
		return runFn(os.Args[1:]...)
	}

	p := &Proc{
		Name: def.Name,
		name: def.Name,
		main: mainFn,
		run:  runFn,
	}

	r.Register(p)

	for _, alias := range def.Aliases {
		if alias != "" && alias != def.Name {
			aliasProc := &Proc{
				Name: alias,
				name: alias,
				main: mainFn,
				run:  runFn,
			}
			r.Register(aliasProc)
		}
	}

	return p
}

// New creates and registers a Proc in one step.
func (r *Registry) New(name string, main MainFunc) *Proc {
	return r.Register(&Proc{name: name, main: main})
}

// NewV creates and registers a void virtual program in one step.
// Panics raised during execution (such as from Must or Check methods) are recovered
// and treated as execution errors, writing the error to os.Stderr and exiting with code 1.
func (r *Registry) NewV(name string, main MainFuncV) *Proc {
	if main == nil {
		panic("procs: Proc main func cannot be nil")
	}
	return r.New(name, func() (err error) {
		defer func() {
			if rec := recover(); rec != nil {
				if e, ok := rec.(error); ok {
					err = e
				} else {
					err = fmt.Errorf("%v", rec)
				}
			}
		}()
		main()
		return nil
	})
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

// Register registers a virtual program in the default registry.
// Target can be a procs.Def or an existing *procs.Proc.
func Register(target any) *Proc {
	switch v := target.(type) {
	case Def:
		return defaultRegistry.RegisterDef(v)
	case *Proc:
		return defaultRegistry.Register(v)
	default:
		panic(fmt.Sprintf("procs.Register: unsupported type %T (expected procs.Def or *procs.Proc)", target))
	}
}

// New creates and registers a new virtual program in the default registry.
func New(name string, main MainFunc) *Proc {
	return defaultRegistry.New(name, main)
}

// NewV creates and registers a new void virtual program in the default registry.
// Panics raised during execution (such as from Must or Check methods) are recovered
// and treated as execution errors, writing the error to os.Stderr and exiting with code 1.
func NewV(name string, main MainFuncV) *Proc {
	return defaultRegistry.NewV(name, main)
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
		runErr = p.main()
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
