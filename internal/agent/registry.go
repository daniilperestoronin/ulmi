package agent

import "sync"

// Registry holds a merged, ordered set of agent definitions.
//
// By default it is pre-populated with the built-in agents ("build", "plan").
// When the user provides their own agents those replace the built-ins entirely
// (see NewEmptyRegistry).  A user-defined agent with the same name as a
// built-in replaces it in-place to keep stable ordering.
type Registry struct {
	mu    sync.RWMutex
	defs  map[string]Def
	order []string // stable insertion order
}

// NewRegistry returns a Registry pre-populated with the built-in agents
// (build, plan, ask). Use this when no user-defined agents are present.
func NewRegistry() *Registry {
	r := &Registry{defs: make(map[string]Def)}
	for _, name := range builtinOrder {
		r.defs[name] = builtins[name]
		r.order = append(r.order, name)
	}
	return r
}

// NewEmptyRegistry returns a Registry with no pre-populated agents.
// Use this when the user has defined their own agents and the built-ins should
// not be included.
func NewEmptyRegistry() *Registry {
	return &Registry{defs: make(map[string]Def)}
}

// Register adds (or replaces) a Def in the registry.
//
// When a user-defined agent has the same name as a built-in, the built-in is
// replaced in-place to keep stable ordering.  New names are appended at the end.
func (r *Registry) Register(d Def) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.defs[d.Name]; !exists {
		r.order = append(r.order, d.Name)
	}
	r.defs[d.Name] = d
}

// RegisterAll registers a slice of Def entries.
func (r *Registry) RegisterAll(defs []Def) {
	for _, d := range defs {
		r.Register(d)
	}
}

// Lookup returns the Def registered under name.
// Returns false when name is not registered.
func (r *Registry) Lookup(name string) (Def, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.defs[name]
	return d, ok
}

// All returns all registered definitions in stable order (built-ins first,
// user-defined in registration order after).
func (r *Registry) All() []Def {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Def, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.defs[name])
	}
	return out
}

// Names returns the names of all registered agents in stable order.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, len(r.order))
	copy(names, r.order)
	return names
}

// Len returns the number of registered agents.
func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.order)
}
