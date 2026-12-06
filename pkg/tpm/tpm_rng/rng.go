// Package tpm_rng supplies the randomness of a simulation session: initial weights, public inputs and
// auxiliary choices (e.g. random tie-breaks). Generators are selected by name, like learning rules and
// stimulation handlers, so new ones can be added without touching the engine:
//
//	OS_ENTROPY  crypto/rand (the operating system's entropy source); not reproducible, seed ignored.
//	PHILOX      Philox4x32-10, bit-exact with cuda-mtpm's Rng.PHILOX (its default).
//	SPLITMIX    SplitMix64 at a counter offset, bit-exact with cuda-mtpm's Rng.SPLITMIX.
//
// Counter-based generators (PHILOX, SPLITMIX) are pure functions of (seed, session, what, where): the same
// (seed, session) gives the same machines and inputs in any order of calls, on any machine, and the same
// values as cuda-mtpm's kernels and mtpm/reference.py. See cuda-mtpm docs/rng.md.
//
// Machine ids follow cuda-mtpm: A = 0, B = 1, attacker p = 2 + p.
package tpm_rng

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Machine ids shared with cuda-mtpm.
const (
	MachineA             = 0
	MachineB             = 1
	FirstAttackerMachine = 2
)

// SessionRNG is the randomness of one session (one A/B key exchange plus its attackers).
// It is not safe for concurrent use; a session runs on one goroutine.
type SessionRNG interface {
	// InitialWeights returns the initial weights of machine `machine`, one [K_l][N_l] matrix per layer,
	// values in [-l, l].
	InitialWeights(machine int, k, n []int, l int) [][][]int
	// Stimulus writes the public first-layer input of 0-based `step` ([k][n], values in ±{1..m}) into
	// dst, reusing its backing arrays when they are large enough, and returns it.
	Stimulus(dst [][]int, step int64, k, n, m int) [][]int
	// Intn returns a value in [0, n) for auxiliary choices. For counter-based generators the sequence is
	// deterministic for a (seed, session) but has no cuda-mtpm counterpart yet (see docs/REQUIREMENTS.md).
	Intn(n int) int
}

// Generator creates the SessionRNG of each session.
type Generator interface {
	// Name is the canonical name, as stored in the database.
	Name() string
	// Seeded reports whether results depend only on (seed, session), i.e. are reproducible.
	Seeded() bool
	// ValidateInputRange returns an error if the generator cannot produce inputs in ±{1..m}.
	ValidateInputRange(m int) error
	// Session returns the randomness of session `session` under `seed`.
	Session(seed uint64, session int64) SessionRNG
}

var (
	registryMu sync.RWMutex
	registry   = map[string]Generator{}
)

func normalize(name string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(name), "-", "_"))
}

// Register makes a generator available under its name and any aliases. It panics on a duplicate name,
// which can only be a programming error.
func Register(g Generator, aliases ...string) {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, name := range append([]string{g.Name()}, aliases...) {
		key := normalize(name)
		if _, dup := registry[key]; dup {
			panic("tpm_rng: generator registered twice: " + key)
		}
		registry[key] = g
	}
}

// Get returns the generator registered under name (case-insensitive; '-' and '_' are equivalent).
func Get(name string) (Generator, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	if g, ok := registry[normalize(name)]; ok {
		return g, nil
	}
	return nil, fmt.Errorf("unknown RNG %q (available: %s)", name, strings.Join(namesLocked(), ", "))
}

// Names lists the registered names and aliases, sorted.
func Names() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return namesLocked()
}

func namesLocked() []string {
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Default is the generator used when none is configured: the engine's historical behaviour.
const Default = "OS_ENTROPY"

func init() {
	Register(osEntropy{}, "CRYPTO", "OS")
	Register(philox{})
	Register(splitMix{})
}

// ---------------------------------------------------------------------------------------------------
// helpers shared by the generators

// reuse2D returns dst resized to [k][n], reusing backing arrays with enough capacity.
func reuse2D(dst [][]int, k, n int) [][]int {
	if cap(dst) < k {
		dst = make([][]int, k)
	} else {
		dst = dst[:k]
	}
	for i := range dst {
		if cap(dst[i]) < n {
			dst[i] = make([]int, n)
		} else {
			dst[i] = dst[i][:n]
		}
	}
	return dst
}

// weightFromU32 maps a uniform 32-bit integer to a uniform weight in [-l, l] by multiply-shift, exactly
// as cuda-mtpm's weight_from_u32.
func weightFromU32(u uint32, l int) int {
	return int((uint64(u)*uint64(2*l+1))>>32) - l
}

// intnFromU32 maps a uniform 32-bit integer to [0, n) by multiply-shift (bias below n/2^32).
func intnFromU32(u uint32, n int) int {
	return int((uint64(u) * uint64(n)) >> 32)
}

// counterWeights fills the weights of all layers from word(pos), pos = 0..S-1 numbering the weights
// across layers (layer 0 first, neuron-major), as cuda-mtpm lays out a machine's weight row.
func counterWeights(k, n []int, l int, word func(pos int) uint32) [][][]int {
	w := make([][][]int, len(k))
	pos := 0
	for layer := range k {
		w[layer] = make([][]int, k[layer])
		for j := range w[layer] {
			w[layer][j] = make([]int, n[layer])
			for i := range w[layer][j] {
				w[layer][j][i] = weightFromU32(word(pos), l)
				pos++
			}
		}
	}
	return w
}

// bitsStimulus fills a [k][n] ±1 input from 32-bit words, bit idx = j*n + i, LSB first, 1 -> +1, as
// cuda-mtpm's input_bit. word(w) returns word w of this step.
func bitsStimulus(dst [][]int, k, n int, word func(w int) uint32) [][]int {
	dst = reuse2D(dst, k, n)
	var cur uint32
	for j := 0; j < k; j++ {
		for i := 0; i < n; i++ {
			idx := j*n + i
			if idx&31 == 0 {
				cur = word(idx >> 5)
			}
			if (cur>>(idx&31))&1 == 1 {
				dst[j][i] = 1
			} else {
				dst[j][i] = -1
			}
		}
	}
	return dst
}

func validateBinaryInputs(name string, m int) error {
	if m != 1 {
		return fmt.Errorf("RNG %s produces ±1 inputs only (as cuda-mtpm); got M = %d", name, m)
	}
	return nil
}
