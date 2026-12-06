package attacks

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

// TieBreaker chooses which last-layer neuron the geometric correction flips when several share the
// smallest |local field|. Strategies are selected by name (simulation.yaml `tie_break`); add new ones
// with RegisterTieBreaker.
type TieBreaker interface {
	// Name is the canonical name, as stored in the database.
	Name() string
	// Pick returns one element of candidates (non-empty, ascending neuron indexes). Any randomness must
	// come from rng, so seeded runs stay reproducible.
	Pick(candidates []int, rng tpm_rng.SessionRNG) int
}

// DefaultTieBreak matches cuda-mtpm (argmin: lowest index).
const DefaultTieBreak = "LOWEST_INDEX"

// LowestIndexTieBreak flips the first candidate, as cuda-mtpm does.
type LowestIndexTieBreak struct{}

func (LowestIndexTieBreak) Name() string                                    { return "LOWEST_INDEX" }
func (LowestIndexTieBreak) Pick(candidates []int, _ tpm_rng.SessionRNG) int { return candidates[0] }

// RandomTieBreak flips a uniformly random candidate. No cuda-mtpm counterpart yet.
type RandomTieBreak struct{}

func (RandomTieBreak) Name() string { return "RANDOM" }
func (RandomTieBreak) Pick(candidates []int, rng tpm_rng.SessionRNG) int {
	if len(candidates) == 1 {
		return candidates[0] // no draw: keeps the aux stream untouched when there is no tie
	}
	return candidates[rng.Intn(len(candidates))]
}

var tieBreakers = map[string]TieBreaker{}

// RegisterTieBreaker makes a strategy available under its name and aliases (call from init).
func RegisterTieBreaker(t TieBreaker, aliases ...string) {
	for _, name := range append([]string{t.Name()}, aliases...) {
		key := normalizeName(name)
		if _, dup := tieBreakers[key]; dup {
			panic("tie-break strategy registered twice: " + key)
		}
		tieBreakers[key] = t
	}
}

// GetTieBreaker returns the strategy registered under name; empty means DefaultTieBreak.
func GetTieBreaker(name string) (TieBreaker, error) {
	if strings.TrimSpace(name) == "" {
		name = DefaultTieBreak
	}
	if t, ok := tieBreakers[normalizeName(name)]; ok {
		return t, nil
	}
	names := make([]string, 0, len(tieBreakers))
	for n := range tieBreakers {
		names = append(names, n)
	}
	sort.Strings(names)
	return nil, fmt.Errorf("unknown tie-break strategy %q (available: %s)", name, strings.Join(names, ", "))
}

func normalizeName(name string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(name), "-", "_"))
}

func init() {
	RegisterTieBreaker(LowestIndexTieBreak{}, "LOWEST", "FIRST")
	RegisterTieBreaker(RandomTieBreak{})
}
