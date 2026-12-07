package replaybench

import (
	"testing"
	"time"
	"unsafe"

	config_manager "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/config_manager/load"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine/attacks"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine/sync"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

const attackers = 100

// Two networks from cuda-mtpm's stored datasets, both PARTIAL_OVERLAP, L = 3, HEBBIAN:
// small = depth_rw's (12,3) x (248,10), 3006 weights per machine; large = N1_1000's (60,3) x (1000,58), 60174.
var networks = []struct {
	name  string
	K, N  []int
	steps int // step limit per session: enough for a stable average, short enough to finish in seconds
}{
	{"small_3k", []int{12, 3}, []int{248, 10}, 20000},
	{"large_60k", []int{60, 3}, []int{1000, 58}, 1500},
}

func setup(b *testing.B, K, N []int, steps int) (engine.MTPMSettings, tpm_rng.Generator, config_manager.SimulationConfig) {
	b.Helper()
	settings := engine.NewMTPMSettings(K, N, 3, 1, len(K), "HEBBIAN", "PARTIAL_OVERLAP")
	gen, err := tpm_rng.Get("PHILOX")
	if err != nil {
		b.Fatal(err)
	}
	cfg := config_manager.DefaultSimulationConfig()
	cfg.IterationLimit = steps
	cfg.DefaultAttackerLimit = attackers
	return settings, gen, cfg
}

func weights(K, N []int) int {
	s := 0
	for i := range K {
		s += K[i] * N[i]
	}
	return s
}

// report adds ms per simulated step (sessions can end before the limit, so time is divided by the steps run) and
// the memory of one full state's weights.
func report(b *testing.B, elapsed time.Duration, steps, machines, size int) {
	if steps == 0 {
		b.Fatal("no steps simulated")
	}
	b.ReportMetric(float64(elapsed.Microseconds())/1000/float64(steps), "ms/step")
	b.ReportMetric(float64(steps)/float64(b.N), "steps/session")
	b.ReportMetric(float64(size*machines)*float64(unsafe.Sizeof(int(0)))/(1<<20), "MiB/state")
}

func BenchmarkSync(b *testing.B) {
	for _, n := range networks {
		b.Run(n.name, func(b *testing.B) {
			settings, gen, cfg := setup(b, n.K, n.N, n.steps)
			tracked := engine.NewTrackedSession(settings, b.N, 1)
			steps := 0
			b.ResetTimer()
			start := time.Now()
			for i := 0; i < b.N; i++ {
				src := engine.SessionSource{Generator: gen, Seed: 7, Session: int64(i)}
				res := sync.SimulateTrackedSync(tracked, src, cfg, config_manager.TrackingConfig{})
				steps += res.Iterations.StimulateIterations
			}
			report(b, time.Since(start), steps, 2, weights(n.K, n.N))
		})
	}
}

func BenchmarkAttack(b *testing.B) {
	tieBreak, err := attacks.GetTieBreaker(attacks.DefaultTieBreak)
	if err != nil {
		b.Fatal(err)
	}
	for _, attack := range []string{"GEOMETRIC", "MAJORITY"} {
		for _, n := range networks {
			b.Run(attack+"/"+n.name, func(b *testing.B) {
				settings, gen, cfg := setup(b, n.K, n.N, n.steps)
				tracked := engine.NewTrackedSession(settings, b.N, 1)
				steps := 0
				b.ResetTimer()
				start := time.Now()
				for i := 0; i < b.N; i++ {
					src := engine.SessionSource{Generator: gen, Seed: 7, Session: int64(i)}
					res := attacks.RunTrackedAttack(tracked, attack, tieBreak, src, cfg, config_manager.TrackingConfig{})
					steps += res.FinalState.StimulateIterations
				}
				report(b, time.Since(start), steps, 2+attackers, weights(n.K, n.N))
			})
		}
	}
}
