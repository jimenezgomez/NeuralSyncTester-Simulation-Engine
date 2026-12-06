package tpm_learnRules

import (
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_core"
)

type TPMLearnRuleHandler interface {
	TPMLearnLayer(k int, n int, l int, weights [][]int, stimulus [][]int, outputs []int, output_a int, output_b int)
}

type HebbianLearnRule struct{}
type AntiHebbianLearnRule struct{}
type RandomWalkLearnRule struct{}

// Canonical names are the ones already stored in the database.
func init() {
	Register("HEBBIAN", HebbianLearnRule{}, registry.Meta{
		Engines: registry.CudaMtpm, Description: "w += x*tau where sigma == tau (every layer)"})
	Register("ANTI-HEBBIAN", AntiHebbianLearnRule{}, registry.Meta{Aliases: []string{"ANTIHEBBIAN"},
		Engines: registry.CudaMtpm, Description: "w -= x*tau where sigma == tau (every layer)"})
	Register("RANDOM-WALK", RandomWalkLearnRule{}, registry.Meta{Aliases: []string{"RANDOM", "RANDOMWALK"},
		Engines: registry.CudaMtpm, Description: "w += x where sigma == tau (every layer)"})
}

func (learnRule HebbianLearnRule) TPMLearnLayer(k int, n int, l int, weights [][]int, stimulus [][]int, outputs []int, output_a int, output_b int) {
	agreement := tpm_core.HeavisideStep(output_a * output_b)
	for i := 0; i < k; i++ {
		matchesOutput := tpm_core.HeavisideStep(outputs[i] * output_a)
		for j := 0; j < n; j++ {
			newWeight := weights[i][j] + stimulus[i][j]*output_a*matchesOutput*agreement
			weights[i][j] = tpm_core.GFunction(newWeight, l)
		}
	}
}

func (learnRule AntiHebbianLearnRule) TPMLearnLayer(k int, n int, l int, weights [][]int, stimulus [][]int, outputs []int, output_a int, output_b int) {
	agreement := tpm_core.HeavisideStep(output_a * output_b)
	for i := 0; i < k; i++ {
		matchesOutput := tpm_core.HeavisideStep(outputs[i] * output_a)
		for j := 0; j < n; j++ {
			newWeight := weights[i][j] - stimulus[i][j]*output_a*matchesOutput*agreement
			weights[i][j] = tpm_core.GFunction(newWeight, l)
		}
	}
}

func (learnRule RandomWalkLearnRule) TPMLearnLayer(k int, n int, l int, weights [][]int, stimulus [][]int, outputs []int, output_a int, output_b int) {
	agreement := tpm_core.HeavisideStep(output_a * output_b)
	for i := 0; i < k; i++ {
		matchesOutput := tpm_core.HeavisideStep(outputs[i] * output_a)
		for j := 0; j < n; j++ {
			newWeight := weights[i][j] + stimulus[i][j]*matchesOutput*agreement
			weights[i][j] = tpm_core.GFunction(newWeight, l)
		}
	}
}
