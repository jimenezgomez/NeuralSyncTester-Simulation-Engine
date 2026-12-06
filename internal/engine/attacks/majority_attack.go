package attacks

import (
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

//Original publication:
//L. N. Shacham, E. Klein, R. Mislovaty, I. Kanter, and W. Kinzel. Cooperating attackers in neural cryptography.
// Phys. Rev. E, 69(6):066137, 2004.
//
// Parity reference: cuda-mtpm, mtpm/reference.py (_swarm) and mtpm/csrc/swarm_pass.cu.

func init() {
	RegisterAttack("MAJORITY", NewMajorityAttack, registry.Meta{Aliases: []string{"MAJORITY_FLIPPING"}, Engines: registry.CudaMtpm,
		Description: "geometric; from step 100, odd steps adopt the most common last-layer pattern"})
}

func NewMajorityAttack(attackSettings AttackSettings, simulationInstance *engine.SimulationInstance, rng tpm_rng.SessionRNG) AttackInstance {
	attackerCount := attackSettings.AttackerLimit
	attackers := newAttackers(attackSettings.MTPMSettings, rng, attackerCount)
	attackInstance := AttackInstance{
		SimulationInstance: simulationInstance,
		rng:                rng,
		attackerCount:      attackerCount,
		attackerExec:       ExecMajorityAttack,
		attackerCheck:      CheckMajorityAttack,
		attackerStates:     attackers,
	}
	return attackInstance
}

// "Additionally, E replaces the majority attack by the geometric attack
// in the first 100 time steps of the synchronization process."
// A. Ruttor, “Neural synchronization and cryptography,” Jan. 2006.
// Note: The original attack proposal says "after a waiting time of about 1/3 of the entire synhronization time"
var START_PHASE_THRESHOLD = 100

// MAX_MAJORITY_K is the widest last layer the vote supports (patterns are encoded in a uint64).
// cuda-mtpm limits it further to 12 (shared-memory histogram).
const MAX_MAJORITY_K = 64

// isMajorityStep reports whether 0-based step `step` is a voting step: odd steps (even when counted
// from 1) once the waiting time has passed. Same condition as cuda-mtpm: (step & 1) && step >= wait.
func isMajorityStep(step int) bool {
	return step&1 == 1 && step >= START_PHASE_THRESHOLD
}

func ExecMajorityAttack(settings *AttackSettings, sessionState *AttackInstance, output_A, output_B int, input_stimulus [][]int) {
	// StimulateIterations was already incremented for this step, so the 0-based step is one less.
	step := sessionState.StimulateIterations - 1

	//"In every odd time step we perform the regular skipping attack,
	//and in every even time step we perform a majority-flipping procedure (...)"
	//L. N. Shacham, E. Klein, R. Mislovaty, I. Kanter, and W. Kinzel. Cooperating attackers in neural cryptography.
	// Phys. Rev. E, 69(6):066137, 2004.
	if !isMajorityStep(step) {
		for _, attacker := range sessionState.attackerStates {
			attacker.Stimulate(settings.MTPMSettings, input_stimulus)
			learnGeomAttack(settings, sessionState.rng, attacker, output_A, output_B)
		}
		return
	}

	// Every attacker stimulates and applies the geometric correction, then all of them adopt the
	// most common last-layer representation. Hidden layers keep (and learn with) their own sigmas.
	elected := getMostCommonCombination(*settings, sessionState.rng, sessionState.attackerStates, input_stimulus, output_A)
	lastLayerIndex := settings.H - 1
	for _, attacker := range sessionState.attackerStates {
		copy(attacker.OutputBuffer[lastLayerIndex], elected)
		attacker.LearnWithOutputs(settings.MTPMSettings, output_A, output_B)
	}
}

func CheckMajorityAttack(settings *AttackSettings, sessionState *AttackInstance) int {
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

// getMostCommonCombination stimulates every attacker, applies the geometric correction (so every
// vote has product output_A) and returns the most common last-layer sigma pattern as a new slice.
// Ties go to the larger encoded pattern, as in cuda-mtpm.
func getMostCommonCombination(tpmSettings AttackSettings, rng tpm_rng.SessionRNG, tpmStates []*AttackerState, input_stimulus [][]int, output_A int) []int {
	lastLayerIndex := tpmSettings.H - 1
	kLast := tpmSettings.K[lastLayerIndex]
	if kLast > MAX_MAJORITY_K {
		panic("majority attack supports a last layer of at most 64 neurons")
	}

	counts := make(map[uint64]int)
	for _, tpm := range tpmStates {
		tpm.Stimulate(tpmSettings.MTPMSettings, input_stimulus)
		if tpm.NetworkOutput != output_A {
			flipLowestLocalField(tpmSettings.MTPMSettings, tpm, tpmSettings.tieBreaker(), rng) //This way all attackers have the same output as Alice
		}
		counts[encodeOutputsAsBits(tpm.OutputBuffer[lastLayerIndex])]++
	}

	var winner uint64
	maxCount := 0
	for pattern, count := range counts {
		if count > maxCount || (count == maxCount && pattern > winner) {
			winner, maxCount = pattern, count
		}
	}
	if maxCount == 0 {
		panic("majority vote with no attackers")
	}
	return decodeBitsAsOutputs(winner, kLast)
}

// encodeOutputsAsBits encodes a sigma pattern as an integer, bit j = (sigma_j > 0), LSB first.
// This is cuda-mtpm's encoding, which its tie-break ("larger pattern wins") depends on.
func encodeOutputsAsBits(list []int) uint64 {
	var bits uint64
	for j, v := range list {
		if v > 0 {
			bits |= 1 << uint(j)
		}
	}
	return bits
}

// decodeBitsAsOutputs is the inverse of encodeOutputsAsBits for a pattern of k neurons.
func decodeBitsAsOutputs(bits uint64, k int) []int {
	out := make([]int, k)
	for j := range out {
		if (bits>>uint(j))&1 == 1 {
			out[j] = 1
		} else {
			out[j] = -1
		}
	}
	return out
}
