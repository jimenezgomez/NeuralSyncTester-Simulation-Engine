package attacks

import (
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

// In order to reduce fluctuations
// in our simulations we define a successful attacker as one
// which has 0.98 fraction of correct values for the weights at
// the synchronization time between the parties.

func init() {
	RegisterAttack("SIMPLE", NewSimpleAttack, registry.Meta{Aliases: []string{"NAIVE"}, Engines: registry.CudaMtpm,
		Description: "learns on every A/B learning step with its own sigmas, no correction"})
}

func NewSimpleAttack(attackSettings AttackSettings, simulationInstance *engine.SimulationInstance, rng tpm_rng.SessionRNG) AttackInstance {
	attackerCount := attackSettings.AttackerLimit
	attackers := newAttackers(attackSettings.MTPMSettings, rng, attackerCount)
	attackInstance := AttackInstance{
		SimulationInstance: simulationInstance,
		rng:                rng,
		attackerCount:      attackerCount,
		attackerExec:       ExecSimpleAttack,
		attackerCheck:      CheckSimpleAttack,
		attackerStates:     attackers,
	}
	return attackInstance
}

func ExecSimpleAttack(settings *AttackSettings, sessionState *AttackInstance, output_A, output_B int, input_stimulus [][]int) {
	for _, attacker := range sessionState.attackerStates {
		attacker.Stimulate(settings.MTPMSettings, input_stimulus)
		attacker.LearnWithOutputs(settings.MTPMSettings, output_A, output_B)
	}
}

func CheckSimpleAttack(settings *AttackSettings, sessionState *AttackInstance) int {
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
