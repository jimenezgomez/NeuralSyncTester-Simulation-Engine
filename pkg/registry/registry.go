// Package registry is a small name -> component table shared by every pluggable piece of the engine
// (learning rules, wiring scenarios, attacks, RNGs, tie-breaks).
//
// A component registers itself from its own file's init function; the engine looks it up by the name
// written in the configuration. Adding a component therefore means adding a file, never editing a
// central switch. Lookups ignore case and treat '-', ' ' and '_' as the same character, so
// "Random-Walk", "random walk" and "RANDOM_WALK" all find the same entry.
package registry

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Registry maps names (and aliases) to components of type T. It is safe for concurrent use.
type Registry[T any] struct {
	kind      string // what is registered, for error messages ("learning rule", ...)
	mu        sync.RWMutex
	byKey     map[string]entry[T]
	canonical []string // canonical names, in registration order
}

type entry[T any] struct {
	name  string // canonical name
	value T
}

// New returns an empty registry; kind names the components in error messages.
func New[T any](kind string) *Registry[T] {
	return &Registry[T]{kind: kind, byKey: map[string]entry[T]{}}
}

// Normalize returns the lookup key of a name.
func Normalize(name string) string {
	return strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToUpper(strings.TrimSpace(name)))
}

// Register adds value under its canonical name and any aliases. The canonical name is what Get reports
// back (and what gets stored), so it should be stable. Registering a name twice panics: it can only be
// a programming error, and it is caught at startup.
func (r *Registry[T]) Register(name string, value T, aliases ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range append([]string{name}, aliases...) {
		key := Normalize(n)
		if prev, dup := r.byKey[key]; dup {
			panic(fmt.Sprintf("%s %q registered twice (already as %q)", r.kind, n, prev.name))
		}
		r.byKey[key] = entry[T]{name: name, value: value}
	}
	r.canonical = append(r.canonical, name)
}

// Get returns the component registered under name (or one of its aliases) and its canonical name.
func (r *Registry[T]) Get(name string) (T, string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if e, ok := r.byKey[Normalize(name)]; ok {
		return e.value, e.name, nil
	}
	var zero T
	return zero, "", fmt.Errorf("unknown %s %q (available: %s)", r.kind, name, strings.Join(r.namesLocked(), ", "))
}

// Names returns the canonical names, sorted (aliases are not listed).
func (r *Registry[T]) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.namesLocked()
}

func (r *Registry[T]) namesLocked() []string {
	names := append([]string(nil), r.canonical...)
	sort.Strings(names)
	return names
}
