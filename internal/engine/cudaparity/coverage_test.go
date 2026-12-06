package cudaparity

import (
	"testing"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine/attacks"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_learnRules"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_stimHandlers"
)

// A component may declare registry.CudaMtpm only if the golden data exercises it: the declaration is
// what tells users that results are comparable session by session. Add a case to
// tools/cuda_parity/gen_golden.py before declaring a new component compatible.
func TestCudaMtpmDeclarationsAreCovered(t *testing.T) {
	covered := map[string]map[string]bool{"rule": {}, "scenario": {}, "attack": {}, "rng": {}}
	canonical := func(info registry.Info, err error) string {
		if err != nil {
			t.Fatal(err)
		}
		return info.Name
	}
	for _, c := range loadGolden(t) {
		covered["rule"][canonical(tpm_learnRules.Info(c.Rule))] = true
		covered["scenario"][canonical(tpm_stimHandlers.Info(c.Scenario))] = true
		covered["attack"][canonical(attacks.AttackInfo(c.Attack))] = true
		covered["rng"][canonical(tpm_rng.Info(c.RNG))] = true
	}

	check := func(kind string, list []registry.Info) {
		for _, info := range list {
			if info.Meta.Supports(registry.EngineCudaMtpm) && !covered[kind][info.Name] {
				t.Errorf("%s %s declares cuda-mtpm parity but no golden case covers it", kind, info.Name)
			}
		}
	}
	check("rule", tpm_learnRules.List())
	check("scenario", tpm_stimHandlers.List())
	check("attack", attacks.AttackList())
	check("rng", tpm_rng.List())

	// The attack parity test runs with the default tie-break only.
	for _, info := range attacks.TieBreakList() {
		if info.Meta.Supports(registry.EngineCudaMtpm) && info.Name != attacks.DefaultTieBreak {
			t.Errorf("tie-break %s declares cuda-mtpm parity but only %s is tested", info.Name, attacks.DefaultTieBreak)
		}
	}
}
