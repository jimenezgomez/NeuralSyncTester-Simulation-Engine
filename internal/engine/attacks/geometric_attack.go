package attacks

import (
	"math"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_core"
)

func NewGeomAttack(attackSettings AttackSettings, simulationInstance *engine.SimulationInstance) AttackInstance {
	attackerCount := attackSettings.AttackerLimit
	attackers := make([]*AttackerState, attackerCount)
	for i := 0; i < attackerCount; i++ {
		attackers[i] = &AttackerState{
			MTPMState:     engine.NewMTPMState(attackSettings.MTPMSettings),
			attackerScore: 0, weightOverlap: 0}
	}
	attackInstance := AttackInstance{
		SimulationInstance: simulationInstance,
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
		learnGeomAttack(settings, v, output_A, output_B)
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

func learnGeomAttack(settings *AttackSettings, attacker *AttackerState, output_A, output_B int) {

	if attacker.NetworkOutput != output_A {
		flipLowestLocalField(settings.MTPMSettings, attacker)
	}
	// attacker.Learn(settings.MTPMSettings, output_A) //"... then the attacker updates C by the usual learning rule.
	attacker.LearnWithOutputs(settings.MTPMSettings, output_A, output_B) //"... then the attacker updates C by the usual learning rule.
	// 	- so i guess it is not like the naive attacker and we use the local output?"

}

// flipLowestLocalField Flips the output of the last-layer neuron with the lowest confidence
// (smallest |raw local field|). The flip is done in the attacker's OutputBuffer.
//
// Ties go to the lowest neuron index, as in cuda-mtpm (swarm_pass.cu, reference.py argmin).
// Making the tie-break selectable (e.g. uniformly random among ties) is tracked in docs/REQUIREMENTS.md.
func flipLowestLocalField(settings engine.MTPMSettings, sessionState *AttackerState) {
	lastLayerIndex := settings.H - 1
	lastLayer := sessionState.Weights[lastLayerIndex]

	flipIndex := 0
	minAbsField := math.MaxFloat64
	for neuronIndex := 0; neuronIndex < settings.K[lastLayerIndex]; neuronIndex++ {
		absRawLocalField := math.Abs(
			tpm_core.NeuronLocalFieldRaw(settings.N[lastLayerIndex], lastLayer[neuronIndex],
				sessionState.MTPMState.InputBuffer[lastLayerIndex][neuronIndex]))
		if absRawLocalField < minAbsField { // strict: the first minimum wins
			flipIndex = neuronIndex
			minAbsField = absRawLocalField
		}
	}

	sessionState.OutputBuffer[lastLayerIndex][flipIndex] *= -1
}
