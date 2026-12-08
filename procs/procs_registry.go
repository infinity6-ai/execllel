package procs

import (
	"fmt"
	"sync"
)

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
// It panics if p is nil, has an empty Name, has a nil Run, or if the Name is already registered.
func (r *Registry) Register(p *Proc) *Proc {
	if p == nil {
		panic("procs: cannot register nil Proc")
	}
	if p.Name == "" {
		panic("procs: Proc name cannot be empty")
	}
	if p.Run == nil {
		panic("procs: Proc main func cannot be nil")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.procs[p.Name]; exists {
		panic(fmt.Sprintf("procs: %q is already registered", p.Name))
	}
	r.procs[p.Name] = p
	return p
}

// New creates and registers a Proc in one step.
func (r *Registry) New(name string, run func() error) *Proc {
	return r.Register(&Proc{Name: name, Run: run})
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
