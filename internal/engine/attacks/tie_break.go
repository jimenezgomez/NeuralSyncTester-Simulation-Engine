package attacks

import (
	"strings"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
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

// tieBreakers holds every strategy by name; add one with RegisterTieBreaker from its file's init.
var tieBreakers = registry.New[TieBreaker]("tie-break strategy")

// RegisterTieBreaker makes a strategy available under its name and aliases.
func RegisterTieBreaker(t TieBreaker, aliases ...string) {
	tieBreakers.Register(t.Name(), t, aliases...)
}

// GetTieBreaker returns the strategy registered under name; empty means DefaultTieBreak.
func GetTieBreaker(name string) (TieBreaker, error) {
	if strings.TrimSpace(name) == "" {
		name = DefaultTieBreak
	}
	t, _, err := tieBreakers.Get(name)
	return t, err
}

// TieBreakNames lists the canonical names of the registered strategies.
func TieBreakNames() []string { return tieBreakers.Names() }

func init() {
	RegisterTieBreaker(LowestIndexTieBreak{}, "LOWEST", "FIRST")
	RegisterTieBreaker(RandomTieBreak{})
}
