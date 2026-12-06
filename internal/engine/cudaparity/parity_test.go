package cudaparity

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"testing"

	config_manager "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/config_manager/load"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine/attacks"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine/sync"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

type goldenSession struct {
	Session         int64 `json:"session"`
	SyncSteps       int   `json:"sync_steps"` // -1 = not synchronised within max_steps
	LearnSteps      int   `json:"learn_steps"`
	AttackerMatches []int `json:"attacker_matches"`
}

type goldenCase struct {
	RNG          string          `json:"rng"`
	Seed         uint64          `json:"seed"`
	MaxSteps     int             `json:"max_steps"`
	K            []int           `json:"K"`
	N            []int           `json:"N"`
	L            int             `json:"L"`
	Rule         string          `json:"rule"`
	Scenario     string          `json:"scenario"`
	Attack       string          `json:"attack"`
	Attackers    int             `json:"attackers"`
	MajorityWait int             `json:"majority_wait"`
	Sessions     []goldenSession `json:"sessions"`
}

func loadGolden(t *testing.T) []goldenCase {
	t.Helper()
	data, err := os.ReadFile("testdata/sessions.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Cases []goldenCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Cases) == 0 {
		t.Fatal("no golden cases")
	}
	return golden.Cases
}

func (c goldenCase) name() string {
	return fmt.Sprintf("%s/%s/K%v_N%v_L%d/%s/%s", c.RNG, c.Scenario, c.K, c.N, c.L, c.Rule, c.Attack)
}

func (c goldenCase) setup(t *testing.T) (engine.MTPMSettings, tpm_rng.Generator, config_manager.SimulationConfig) {
	t.Helper()
	if c.MajorityWait != attacks.START_PHASE_THRESHOLD {
		t.Fatalf("golden majority wait %d != engine's %d", c.MajorityWait, attacks.START_PHASE_THRESHOLD)
	}
	settings := engine.NewMTPMSettings(c.K, c.N, c.L, 1, len(c.K), c.Rule, c.Scenario)
	gen, err := tpm_rng.Get(c.RNG)
	if err != nil {
		t.Fatal(err)
	}
	simConfig := config_manager.DefaultSimulationConfig()
	simConfig.IterationLimit = c.MaxSteps
	simConfig.DefaultAttackerLimit = c.Attackers
	return settings, gen, simConfig
}

func dataSize(k, n []int) int {
	s := 0
	for i := range k {
		s += k[i] * n[i]
	}
	return s
}

// TestSyncMatchesCudaMtpm checks pass 1: same sync step and learning steps as cuda-mtpm, session by session.
func TestSyncMatchesCudaMtpm(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range loadGolden(t) {
		key := fmt.Sprintf("%s/%s/K%v_N%v_L%d/%s", c.RNG, c.Scenario, c.K, c.N, c.L, c.Rule)
		if seen[key] { // pass 1 does not depend on the attack
			continue
		}
		seen[key] = true
		t.Run(key, func(t *testing.T) {
			settings, gen, simConfig := c.setup(t)
			tracked := engine.NewTrackedSession(settings, len(c.Sessions), 1)
			for _, want := range c.Sessions {
				source := engine.SessionSource{Generator: gen, Seed: c.Seed, Session: want.Session}
				res := sync.SimulateTrackedSync(tracked, source, simConfig, config_manager.TrackingConfig{})
				checkSync(t, want, res.SessionStatus, res.Iterations, c.MaxSteps)
			}
		})
	}
}

// TestAttacksMatchCudaMtpm checks pass 2: every attacker ends with exactly as many weights equal to A's
// as in cuda-mtpm.
func TestAttacksMatchCudaMtpm(t *testing.T) {
	tieBreak, _ := attacks.GetTieBreaker(attacks.DefaultTieBreak)
	for _, c := range loadGolden(t) {
		t.Run(c.name(), func(t *testing.T) {
			settings, gen, simConfig := c.setup(t)
			tracked := engine.NewTrackedSession(settings, len(c.Sessions), 1)
			size := dataSize(c.K, c.N)
			for _, want := range c.Sessions {
				source := engine.SessionSource{Generator: gen, Seed: c.Seed, Session: want.Session}
				res := attacks.RunTrackedAttack(tracked, c.Attack, tieBreak, source, simConfig, config_manager.TrackingConfig{})
				checkSync(t, want, res.SessionStatus, res.FinalState.SimulationProgress, c.MaxSteps)
				if want.SyncSteps < 0 {
					continue // cuda-mtpm does not attack unsynchronised sessions
				}
				got := make([]int, len(res.AttackerScores))
				for p, score := range res.AttackerScores {
					got[p] = int(math.Round(score * float64(size)))
				}
				if !reflect.DeepEqual(got, want.AttackerMatches) {
					t.Errorf("session %d: attacker matches %v, cuda-mtpm %v", want.Session, got, want.AttackerMatches)
				}
			}
		})
	}
}

func checkSync(t *testing.T, want goldenSession, status string, it engine.SimulationProgress, maxSteps int) {
	t.Helper()
	if want.SyncSteps < 0 {
		if status != "LIMIT_REACHED" || it.StimulateIterations != maxSteps {
			t.Errorf("session %d: status %s after %d steps, cuda-mtpm: not synced within %d",
				want.Session, status, it.StimulateIterations, maxSteps)
		}
		return
	}
	if status == "LIMIT_REACHED" || it.StimulateIterations != want.SyncSteps || it.LearnIterations != want.LearnSteps {
		t.Errorf("session %d: %s at step %d (%d learning), cuda-mtpm: synced at %d (%d learning)",
			want.Session, status, it.StimulateIterations, it.LearnIterations, want.SyncSteps, want.LearnSteps)
	}
}
