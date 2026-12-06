package attacks

import (
	"testing"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

func TestGetTieBreaker(t *testing.T) {
	for name, want := range map[string]string{"": "LOWEST_INDEX", "lowest-index": "LOWEST_INDEX", "RANDOM": "RANDOM"} {
		tb, err := GetTieBreaker(name)
		if err != nil || tb.Name() != want {
			t.Errorf("GetTieBreaker(%q) = %v, %v; want %s", name, tb, err, want)
		}
	}
	if _, err := GetTieBreaker("HIGHEST"); err == nil {
		t.Error("unknown strategy must fail")
	}
}

func TestRandomTieBreak(t *testing.T) {
	gen, _ := tpm_rng.Get("PHILOX")
	candidates := []int{1, 4, 6}

	rng := gen.Session(3, 0)
	seen := map[int]int{}
	for i := 0; i < 3000; i++ {
		seen[RandomTieBreak{}.Pick(candidates, rng)]++
	}
	for _, c := range candidates {
		if seen[c] < 800 { // expected 1000 each
			t.Errorf("candidate %d picked %d times out of 3000", c, seen[c])
		}
	}
	if len(seen) != len(candidates) {
		t.Errorf("picked outside the candidates: %v", seen)
	}

	// Seeded: the same session repeats the same picks.
	a, b := gen.Session(3, 1), gen.Session(3, 1)
	for i := 0; i < 100; i++ {
		if (RandomTieBreak{}).Pick(candidates, a) != (RandomTieBreak{}).Pick(candidates, b) {
			t.Fatal("random tie-break not reproducible under a seeded generator")
		}
	}
}

// Every name the former attack switch accepted must still resolve, to one canonical name per attack.
func TestAttackNamesBackwardCompatible(t *testing.T) {
	for name, want := range map[string]string{
		"SIMPLE": "SIMPLE", "naive": "SIMPLE", "GEOMETRIC": "GEOMETRIC",
		"MAJORITY": "MAJORITY", "MAJORITY-FLIPPING": "MAJORITY", "majority flipping": "MAJORITY",
	} {
		if _, canonical, err := GetAttack(name); err != nil || canonical != want {
			t.Errorf("GetAttack(%q) = %q, %v; want %q", name, canonical, err, want)
		}
	}
	if _, _, err := GetAttack("GENETIC"); err == nil {
		t.Error("unknown attack must fail")
	}
}

func TestAttackEngineGaps(t *testing.T) {
	lowest, _ := GetTieBreaker("LOWEST_INDEX")
	random, _ := GetTieBreaker("RANDOM")
	if gaps := EngineGaps("MAJORITY", lowest, registry.EngineCudaMtpm); len(gaps) != 0 {
		t.Errorf("MAJORITY + LOWEST_INDEX reported gaps: %v", gaps)
	}
	if gaps := EngineGaps("GEOMETRIC", random, registry.EngineCudaMtpm); len(gaps) != 1 || gaps[0] != "tie-break RANDOM" {
		t.Errorf("GEOMETRIC + RANDOM gaps = %v, want the tie-break", gaps)
	}
}
