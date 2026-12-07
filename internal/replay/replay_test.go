package replay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	config_manager "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/config_manager/load"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine/sync"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

func spec(k, n []int, l int, rule, scenario, gen string, seed uint64, session int64, maxSteps int) Spec {
	return Spec{
		Network:  NetworkSpec{K: k, N: n, L: l, M: 1, Scenario: scenario, Rule: rule},
		RNG:      RNGSpec{Generator: gen, Seed: strconv.FormatUint(seed, 10), Session: session},
		MaxSteps: maxSteps,
	}
}

// runSync resolves and simulates a spec on the calling goroutine.
func runSync(t *testing.T, s Spec, every int) *Replay {
	t.Helper()
	limits := DefaultLimits
	limits.CheckpointEvery = every
	r, err := resolve(s, limits)
	if err != nil {
		t.Fatal(err)
	}
	rp := newReplay("t", s, r, every)
	rp.run(context.Background())
	if st := rp.Status(); st.State != StateDone {
		t.Fatalf("replay ended %s: %s", st.State, st.Error)
	}
	return rp
}

type goldenCase struct {
	RNG      string `json:"rng"`
	Seed     uint64 `json:"seed"`
	MaxSteps int    `json:"max_steps"`
	K        []int  `json:"K"`
	N        []int  `json:"N"`
	L        int    `json:"L"`
	Rule     string `json:"rule"`
	Scenario string `json:"scenario"`
	Sessions []struct {
		Session    int64 `json:"session"`
		SyncSteps  int   `json:"sync_steps"`
		LearnSteps int   `json:"learn_steps"`
	} `json:"sessions"`
}

// TestReplayMatchesCudaMtpm: a replay ends at the same step, with the same learn steps, as cuda-mtpm's golden
// sessions (the batch engine's parity data, internal/engine/cudaparity).
func TestReplayMatchesCudaMtpm(t *testing.T) {
	data, err := os.ReadFile("../engine/cudaparity/testdata/sessions.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct{ Cases []goldenCase }
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range golden.Cases {
		key := fmt.Sprintf("%s/%s/K%v_N%v_L%d/%s", c.RNG, c.Scenario, c.K, c.N, c.L, c.Rule)
		if seen[key] {
			continue
		}
		seen[key] = true
		t.Run(key, func(t *testing.T) {
			for _, want := range c.Sessions {
				rp := runSync(t, spec(c.K, c.N, c.L, c.Rule, c.Scenario, c.RNG, c.Seed, want.Session, c.MaxSteps), 64)
				res := rp.Status().Result
				if want.SyncSteps < 0 {
					if res.Status != "LIMIT_REACHED" || res.Steps != c.MaxSteps {
						t.Errorf("session %d: %+v, cuda-mtpm: not synced", want.Session, res)
					}
					continue
				}
				if res.Status != "ON_SYNC" || res.Steps != want.SyncSteps || res.LearnSteps != want.LearnSteps {
					t.Errorf("session %d: %+v, cuda-mtpm: synced at %d (%d learning)",
						want.Session, res, want.SyncSteps, want.LearnSteps)
				}
			}
		})
	}
}

// TestReplayMatchesBatchEngine: same end and same final weights as sync.SimulateTrackedSync, including a session
// stopped by the step limit; and the summary agrees with the result.
func TestReplayMatchesBatchEngine(t *testing.T) {
	cases := []Spec{
		spec([]int{6, 3}, []int{6, 2}, 2, "RANDOM-WALK", "NO_OVERLAP", "PHILOX", 3, 5, 20000),
		spec([]int{4, 2}, []int{8, 3}, 3, "HEBBIAN", "PARTIAL_OVERLAP", "SPLITMIX", 11, 0, 20000),
		spec([]int{4, 2}, []int{8, 4}, 3, "HEBBIAN", "FULL_OVERLAP", "PHILOX", 1, 2, 20000),
		spec([]int{8, 3}, []int{40, 6}, 4, "HEBBIAN", "PARTIAL_OVERLAP", "PHILOX", 9, 1, 300), // limit
	}
	for _, s := range cases {
		t.Run(fmt.Sprintf("%s/%v", s.Network.Scenario, s.Network.K), func(t *testing.T) {
			rp := runSync(t, s, 50)
			res := rp.Status().Result

			settings := engine.NewMTPMSettings(s.Network.K, s.Network.N, s.Network.L, 1, len(s.Network.K), s.Network.Rule, s.Network.Scenario)
			gen, _ := tpm_rng.Get(s.RNG.Generator)
			seed, _ := strconv.ParseUint(s.RNG.Seed, 10, 64)
			cfg := config_manager.DefaultSimulationConfig()
			cfg.IterationLimit = s.MaxSteps
			want := sync.SimulateTrackedSync(engine.NewTrackedSession(settings, 1, 1),
				engine.SessionSource{Generator: gen, Seed: seed, Session: s.RNG.Session}, cfg, config_manager.TrackingConfig{})

			if res.Status != want.SessionStatus || res.Steps != want.Iterations.StimulateIterations ||
				res.LearnSteps != want.Iterations.LearnIterations {
				t.Fatalf("replay %+v, batch engine %s at %d (%d learning)", res, want.SessionStatus,
					want.Iterations.StimulateIterations, want.Iterations.LearnIterations)
			}
			last := rp.Frames(res.Steps, res.Steps+1)
			if len(last) != 1 || !reflect.DeepEqual(last[0].WeightsA, want.FinalState.StateA.Weights) ||
				!reflect.DeepEqual(last[0].WeightsB, want.FinalState.StateB.Weights) {
				t.Fatal("final frame weights differ from the batch engine's final state")
			}

			sum := rp.Summary(0)
			if sum.Steps != res.Steps || len(sum.Matches) != res.Steps+1 {
				t.Fatalf("summary has %d steps / %d rows, result %d", sum.Steps, len(sum.Matches), res.Steps)
			}
			learned := 0
			for _, l := range sum.Learned {
				learned += int(l)
			}
			if learned != res.LearnSteps {
				t.Errorf("summary learned %d, result %d", learned, res.LearnSteps)
			}
			synced := int(sum.Matches[res.Steps]) == sum.TotalWeights
			if synced != (res.Status == "ON_SYNC") {
				t.Errorf("last matches %d of %d with status %s", sum.Matches[res.Steps], sum.TotalWeights, res.Status)
			}
			if synced && sum.Overlap[res.Steps] != 1 {
				t.Errorf("synced overlap %v", sum.Overlap[res.Steps])
			}
		})
	}
}

// TestFramesFromCheckpoints: any frame range, recomputed from checkpoints, equals a straight run that keeps every
// step; details agree with the summary.
func TestFramesFromCheckpoints(t *testing.T) {
	s := spec([]int{4, 2}, []int{8, 3}, 3, "HEBBIAN", "PARTIAL_OVERLAP", "PHILOX", 5, 3, 20000)
	rp := runSync(t, s, 7)
	steps := rp.Status().Result.Steps
	if steps < 40 {
		t.Fatalf("session too short for the test (%d steps)", steps)
	}

	// Reference: every frame from one pass with checkpoints at every step.
	ref := runSync(t, s, 1)
	all := make([]Frame, 0, steps+1)
	for from := 0; from <= steps; from += MaxFrames {
		all = append(all, ref.Frames(from, from+MaxFrames)...)
	}
	if len(all) != steps+1 {
		t.Fatalf("reference has %d frames, want %d", len(all), steps+1)
	}
	sum := rp.Summary(0)
	for i, f := range all {
		if f.Step != i {
			t.Fatalf("frame %d has step %d", i, f.Step)
		}
		if (i == 0) != (f.Detail == nil) {
			t.Fatalf("frame %d detail presence wrong", i)
		}
		if i > 0 && (int8(f.Detail.TauA) != sum.TauA[i] || int8(f.Detail.TauB) != sum.TauB[i] ||
			f.Detail.Learned != (sum.Learned[i] == 1)) {
			t.Fatalf("frame %d detail disagrees with the summary", i)
		}
		if m, _ := compare(f.WeightsA, f.WeightsB); uint32(m) != sum.Matches[i] {
			t.Fatalf("frame %d: %d matches, summary %d", i, m, sum.Matches[i])
		}
	}
	for _, r := range [][2]int{{0, 1}, {0, 9}, {1, 2}, {6, 8}, {7, 8}, {8, 22}, {13, 14}, {steps - 3, steps + 50}, {steps, steps + 1}} {
		got := rp.Frames(r[0], r[1])
		want := all[r[0]:min(r[1], steps+1)]
		if !reflect.DeepEqual(got, want) {
			t.Errorf("frames [%d, %d) differ from the straight run", r[0], r[1])
		}
	}
	if got := rp.Frames(steps+1, steps+5); len(got) != 0 {
		t.Errorf("frames past the end: %d", len(got))
	}
	if got := rp.Frames(0, 10_000); len(got) != min(MaxFrames, steps+1) {
		t.Errorf("frames are not capped at %d: %d", MaxFrames, len(got))
	}
}

func TestSpecValidation(t *testing.T) {
	ok := spec([]int{3}, []int{10}, 3, "HEBBIAN", "NO_OVERLAP", "PHILOX", 7, 0, 1000)
	if _, err := resolve(ok, DefaultLimits); err != nil {
		t.Fatalf("valid spec refused: %v", err)
	}
	mod := func(f func(*Spec)) Spec {
		s := ok
		s.Network.K = append([]int{}, ok.Network.K...)
		s.Network.N = append([]int{}, ok.Network.N...)
		f(&s)
		return s
	}
	unsupportedSpecs := map[string]Spec{
		"attack":      mod(func(s *Spec) { s.Attack = &AttackSpec{Type: "GEOMETRIC", Attackers: 10} }),
		"hidden rule": mod(func(s *Spec) { s.Network.HiddenRule = "bp_full" }),
		"rule":        mod(func(s *Spec) { s.Network.Rule = "NOPE" }),
		"scenario":    mod(func(s *Spec) { s.Network.Scenario = "NOPE" }),
		"generator":   mod(func(s *Spec) { s.RNG.Generator = "NOPE" }),
		"unseeded":    mod(func(s *Spec) { s.RNG.Generator = "OS_ENTROPY" }),
		"M":           mod(func(s *Spec) { s.Network.M = 2 }),
		"steps limit": mod(func(s *Spec) { s.MaxSteps = DefaultLimits.MaxSteps + 1 }),
	}
	for name, s := range unsupportedSpecs {
		if _, err := resolve(s, DefaultLimits); !IsUnsupported(err) {
			t.Errorf("%s: want unsupported, got %v", name, err)
		}
	}
	malformedSpecs := map[string]Spec{
		"layers":   mod(func(s *Spec) { s.Network.N = []int{10, 3} }),
		"zero K":   mod(func(s *Spec) { s.Network.K = []int{0} }),
		"L":        mod(func(s *Spec) { s.Network.L = 0 }),
		"seed":     mod(func(s *Spec) { s.RNG.Seed = "-1" }),
		"session":  mod(func(s *Spec) { s.RNG.Session = -1 }),
		"maxSteps": mod(func(s *Spec) { s.MaxSteps = 0 }),
		"wiring": mod(func(s *Spec) {
			s.Network.K, s.Network.N, s.Network.Scenario = []int{4, 2}, []int{8, 4}, "PARTIAL_OVERLAP"
		}),
	}
	for name, s := range malformedSpecs {
		var se *SpecError
		if _, err := resolve(s, DefaultLimits); !errors.As(err, &se) || se.Unsupported {
			t.Errorf("%s: want malformed, got %v", name, err)
		}
	}
	tight := DefaultLimits
	tight.MemoryBudgetMiB = 1
	big := mod(func(s *Spec) { s.Network.K = []int{100}; s.Network.N = []int{1000}; s.MaxSteps = 1_000_000 })
	if _, err := resolve(big, tight); !IsUnsupported(err) {
		t.Errorf("over budget: want unsupported, got %v", err)
	}
}

// slow is a session that cannot sync within its limit, long enough to still be running during a test.
func slow() Spec {
	return spec([]int{60, 3}, []int{1000, 58}, 3, "HEBBIAN", "PARTIAL_OVERLAP", "PHILOX", 7, 0, 1_000_000)
}

func TestManagerBusyAndDelete(t *testing.T) {
	limits := DefaultLimits
	limits.MaxReplays = 1
	m := NewManager(context.Background(), limits)
	a, err := m.Create(slow())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Create(slow()); !errors.Is(err, ErrBusy) {
		t.Fatalf("second replay: want ErrBusy, got %v", err)
	}
	if m.Get(a.ID) != a || m.Running() != 1 {
		t.Fatal("replay not registered as running")
	}
	if !m.Delete(a.ID) || m.Get(a.ID) != nil {
		t.Fatal("delete did not remove the replay")
	}
	select {
	case <-a.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("deleted replay kept simulating")
	}
	if st := a.Status(); st.State != StateFailed || st.Error != "cancelled" {
		t.Fatalf("deleted replay state %s %q", st.State, st.Error)
	}
	if _, err := m.Create(slow()); err != nil {
		t.Fatalf("slot not freed: %v", err)
	}
}

func TestManagerEvictsFinishedReplays(t *testing.T) {
	// L = 8 cannot sync in 2000 steps: every replay keeps its full summary (~36 KB), so 1 MiB holds about 28.
	limited := spec([]int{24}, []int{100}, 8, "HEBBIAN", "NO_OVERLAP", "PHILOX", 7, 0, 2000)
	limits := DefaultLimits
	limits.MemoryBudgetMiB = 1
	m := NewManager(context.Background(), limits)
	var ids []string
	for i := 0; i < 40; i++ {
		limited.RNG.Session = int64(i)
		rp, err := m.Create(limited)
		if err != nil {
			t.Fatal(err)
		}
		<-rp.Done()
		if res := rp.Status().Result; res.Status != "LIMIT_REACHED" {
			t.Fatalf("session %d synced (%+v): the test needs sessions that reach the limit", i, res)
		}
		ids = append(ids, rp.ID)
		if i == 9 { // read the first five again: least recently read goes first, not oldest
			for _, id := range ids[:5] {
				m.Get(id).Summary(0)
			}
		}
	}
	// Eviction order: 5..9 (created before the re-read), then 0..4, then 10, 11, ... by creation.
	order := append(append(append([]string{}, ids[5:10]...), ids[:5]...), ids[10:]...)
	gone := 0
	for gone < len(order) && m.Get(order[gone]) == nil {
		gone++
	}
	for _, id := range order[gone:] {
		if m.Get(id) == nil {
			t.Fatalf("evicted out of order: %d gone first, then a later one", gone)
		}
	}
	if gone < 6 || gone == len(order) {
		t.Fatalf("%d of %d evicted; the budget should hold some but not all", gone, len(order))
	}
	if m.Get(ids[len(ids)-1]) == nil {
		t.Error("newest replay was evicted")
	}
}
