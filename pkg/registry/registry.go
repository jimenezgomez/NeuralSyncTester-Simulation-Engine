// Package registry is a small name -> component table shared by every pluggable piece of the engine
// (learning rules, wiring scenarios, attacks, RNGs, tie-breaks).
//
// A component registers itself from its own file's init function; the engine looks it up by the name
// written in the configuration. Adding a component therefore means adding a file, never editing a
// central switch. Lookups ignore case and treat '-', ' ' and '_' as the same character, so
// "Random-Walk", "random walk" and "RANDOM_WALK" all find the same entry.
//
// Each entry carries Meta: aliases, a description, and the other engines that implement the same
// component bit for bit (e.g. cuda-mtpm), so a configuration can be checked for comparability.
package registry

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Engines other than this one that a component can declare parity with.
const (
	// EngineCudaMtpm is cuda-mtpm, the sibling submodule ../cuda-mtpm of NeuralSyncTester (CUDA kernels and mtpm/reference.py).
	EngineCudaMtpm = "cuda-mtpm"
)

// CudaMtpm is the Engines value of a component that matches cuda-mtpm bit for bit. Declare it only when
// the parity tests (internal/engine/cudaparity) cover the component.
var CudaMtpm = []string{EngineCudaMtpm}

// Meta describes a registered component.
type Meta struct {
	Aliases     []string // other accepted names
	Engines     []string // other engines implementing it bit for bit (EngineCudaMtpm, ...)
	Description string   // one line, for listings (e.g. the web interface)
}

// Supports reports whether the component is also implemented by engine.
func (m Meta) Supports(engine string) bool { return slices.Contains(m.Engines, engine) }

// Info is a registered component's canonical name and metadata.
type Info struct {
	Name string
	Meta Meta
}

// Registry maps names (and aliases) to components of type T. It is safe for concurrent use.
type Registry[T any] struct {
	kind      string // what is registered, for error messages ("learning rule", ...)
	mu        sync.RWMutex
	byKey     map[string]*entry[T]
	canonical []*entry[T] // in registration order
}

type entry[T any] struct {
	name  string // canonical name
	value T
	meta  Meta
}

// New returns an empty registry; kind names the components in error messages.
func New[T any](kind string) *Registry[T] {
	return &Registry[T]{kind: kind, byKey: map[string]*entry[T]{}}
}

// Normalize returns the lookup key of a name.
func Normalize(name string) string {
	return strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToUpper(strings.TrimSpace(name)))
}

// Register adds value under its canonical name and meta.Aliases. The canonical name is what Get reports
// back (and what gets stored), so it should be stable. Registering a name twice panics: it can only be
// a programming error, and it is caught at startup.
func (r *Registry[T]) Register(name string, value T, meta Meta) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := &entry[T]{name: name, value: value, meta: meta}
	for _, n := range append([]string{name}, meta.Aliases...) {
		key := Normalize(n)
		if prev, dup := r.byKey[key]; dup {
			panic(fmt.Sprintf("%s %q registered twice (already as %q)", r.kind, n, prev.name))
		}
		r.byKey[key] = e
	}
	r.canonical = append(r.canonical, e)
}

// Get returns the component registered under name (or one of its aliases) and its canonical name.
func (r *Registry[T]) Get(name string) (T, string, error) {
	e, err := r.lookup(name)
	if err != nil {
		var zero T
		return zero, "", err
	}
	return e.value, e.name, nil
}

// Info returns the canonical name and metadata of the component registered under name.
func (r *Registry[T]) Info(name string) (Info, error) {
	e, err := r.lookup(name)
	if err != nil {
		return Info{}, err
	}
	return Info{Name: e.name, Meta: e.meta}, nil
}

// List returns every component's canonical name and metadata, sorted by name.
func (r *Registry[T]) List() []Info {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Info, len(r.canonical))
	for i, e := range r.canonical {
		out[i] = Info{Name: e.name, Meta: e.meta}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Names returns the canonical names, sorted (aliases are not listed).
func (r *Registry[T]) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.namesLocked()
}

func (r *Registry[T]) lookup(name string) (*entry[T], error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if e, ok := r.byKey[Normalize(name)]; ok {
		return e, nil
	}
	return nil, fmt.Errorf("unknown %s %q (available: %s)", r.kind, name, strings.Join(r.namesLocked(), ", "))
}

func (r *Registry[T]) namesLocked() []string {
	names := make([]string, len(r.canonical))
	for i, e := range r.canonical {
		names[i] = e.name
	}
	sort.Strings(names)
	return names
}
