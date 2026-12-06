package engine

import (
	"reflect"
	"testing"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_learnRules"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

// checkedHebbian is a whole-network rule that checks the view it receives, then applies classic Hebbian
// learning to every layer. It must give exactly the weights of the registered per-layer HEBBIAN rule.
type checkedHebbian struct{}

var activeTest *testing.T

func (checkedHebbian) LearnNetwork(net tpm_learnRules.Network, outputA, outputB int) {
	t := activeTest
	if net.InputIndex == nil {
		t.Fatal("wiring index missing from the network view")
	}
	for l := 1; l < len(net.K); l++ {
		for j := 0; j < net.K[l]; j++ {
			for k := 0; k < net.N[l]; k++ {
				if net.Inputs[l][j][k] != net.Outputs[l-1][net.InputIndex(l, j, k)] {
					t.Fatalf("layer %d neuron %d input %d does not match the output InputIndex points to", l, j, k)
				}
			}
		}
	}
	tpm_learnRules.PerLayer{Rule: tpm_learnRules.HebbianLearnRule{}}.LearnNetwork(net, outputA, outputB)
}

func init() {
	tpm_learnRules.RegisterNetwork("TEST-CHECKED-HEBBIAN", checkedHebbian{}, registry.Meta{})
}

func TestNetworkLearnRule(t *testing.T) {
	activeTest = t
	gen, _ := tpm_rng.Get("PHILOX")
	for _, c := range []struct {
		scenario string
		K, N     []int
	}{
		{"NO_OVERLAP", []int{12, 4, 2}, []int{10, 3, 2}},
		{"PARTIAL_OVERLAP", []int{7, 5, 3}, []int{10, 3, 3}},
		{"FULL_OVERLAP", []int{6, 4, 3}, []int{10, 6, 4}},
	} {
		classic := NewMTPMSettings(c.K, c.N, 3, 1, len(c.K), "HEBBIAN", c.scenario)
		network := NewMTPMSettings(c.K, c.N, 3, 1, len(c.K), "test checked hebbian", c.scenario)
		rngA, rngB := gen.Session(5, 0), gen.Session(5, 0)
		a := NewMTPMStateFrom(classic, rngA, tpm_rng.MachineA)
		b := NewMTPMStateFrom(network, rngB, tpm_rng.MachineA)
		var x [][]int
		for step := int64(0); step < 300; step++ {
			x = rngA.Stimulus(x, step, c.K[0], c.N[0], 1)
			a.Stimulate(classic, x)
			b.Stimulate(network, x)
			a.Learn(classic, a.NetworkOutput) // learn every step, towards its own output
			b.Learn(network, b.NetworkOutput)
		}
		if !reflect.DeepEqual(a.Weights, b.Weights) {
			t.Errorf("%s: whole-network rule diverged from the per-layer rule", c.scenario)
		}
	}
}

func TestEngineGaps(t *testing.T) {
	s := NewMTPMSettings([]int{3}, []int{4}, 3, 1, 1, "HEBBIAN", "NO_OVERLAP")
	if gaps := s.EngineGaps(registry.EngineCudaMtpm); len(gaps) != 0 {
		t.Errorf("classic settings reported gaps: %v", gaps)
	}
	s = NewMTPMSettings([]int{3}, []int{4}, 3, 1, 1, "TEST-CHECKED-HEBBIAN", "NO_OVERLAP")
	if gaps := s.EngineGaps(registry.EngineCudaMtpm); !reflect.DeepEqual(gaps, []string{"learning rule TEST-CHECKED-HEBBIAN"}) {
		t.Errorf("gaps = %v, want the test rule", gaps)
	}
}
