package attacks

import (
	"math"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_core"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

func init() {
	RegisterAttack("GEOMETRIC", NewGeomAttack, registry.Meta{Aliases: []string{"FLIPPING"}, Engines: registry.CudaMtpm,
		Description: "on a wrong tau, flips the last-layer neuron with the smallest |h|, then learns"})
}

func NewGeomAttack(attackSettings AttackSettings, simulationInstance *engine.SimulationInstance, rng tpm_rng.SessionRNG) AttackInstance {
	attackerCount := attackSettings.AttackerLimit
	attackers := newAttackers(attackSettings.MTPMSettings, rng, attackerCount)
	attackInstance := AttackInstance{
		SimulationInstance: simulationInstance,
		rng:                rng,
		attackerCount:      attackerCount,
		attackerExec:       ExecGeomAttack,
		attackerCheck:      CheckGeomAttack,
		attackerStates:     attackers,
	}
	return attackInstance
}

func ExecGeomAttack(settings *AttackSettings, sessionState *AttackInstance, output_A, output_B int, input_stimulus [][]int) {
	for _, v := range sessionState.attackerStates {
		v.Stimulate(settings.MTPMSettings, input_stimulus)
		learnGeomAttack(settings, sessionState.rng, v, output_A, output_B)
	}
}

func CheckGeomAttack(settings *AttackSettings, sessionState *AttackInstance) int {
	state := 0
	if engine.CompareWeights(settings.MTPMSettings, sessionState.StateA, sessionState.StateB) {
		state = 1
		for _, attacker := range sessionState.attackerStates {
			if engine.CompareWeights(settings.MTPMSettings, sessionState.StateA, attacker.MTPMState) {
				state = -1
				break
			}
		}
	}

	return state
}

func learnGeomAttack(settings *AttackSettings, rng tpm_rng.SessionRNG, attacker *AttackerState, output_A, output_B int) {

	if attacker.NetworkOutput != output_A {
		flipLowestLocalField(settings.MTPMSettings, attacker, settings.tieBreaker(), rng)
	}
	// attacker.Learn(settings.MTPMSettings, output_A) //"... then the attacker updates C by the usual learning rule.
	attacker.LearnWithOutputs(settings.MTPMSettings, output_A, output_B) //"... then the attacker updates C by the usual learning rule.
	// 	- so i guess it is not like the naive attacker and we use the local output?"

}

// flipLowestLocalField Flips the output of the last-layer neuron with the lowest confidence
// (smallest |raw local field|). The flip is done in the attacker's OutputBuffer.
//
// Ties are resolved by tieBreak (default LOWEST_INDEX, as cuda-mtpm's argmin); rng serves strategies
// that draw at random.
func flipLowestLocalField(settings engine.MTPMSettings, sessionState *AttackerState, tieBreak TieBreaker, rng tpm_rng.SessionRNG) {
	lastLayerIndex := settings.H - 1
	lastLayer := sessionState.Weights[lastLayerIndex]

	var candidates []int // neurons with the smallest |h|, ascending
	minAbsField := math.MaxFloat64
	for neuronIndex := 0; neuronIndex < settings.K[lastLayerIndex]; neuronIndex++ {
		absRawLocalField := math.Abs(
			tpm_core.NeuronLocalFieldRaw(settings.N[lastLayerIndex], lastLayer[neuronIndex],
				sessionState.MTPMState.InputBuffer[lastLayerIndex][neuronIndex]))
		switch {
		case absRawLocalField < minAbsField:
			candidates = append(candidates[:0], neuronIndex)
			minAbsField = absRawLocalField
		case absRawLocalField == minAbsField:
			candidates = append(candidates, neuronIndex)
		}
	}

	flipIndex := tieBreak.Pick(candidates, rng)
	sessionState.OutputBuffer[lastLayerIndex][flipIndex] *= -1
}
