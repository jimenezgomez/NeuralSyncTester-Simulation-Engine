package engine

import (
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_core"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_learnRules"
)

func (mtpmState *MTPMState) Stimulate(settings MTPMSettings, firstLayerInput [][]int) {
	inputs := mtpmState.InputBuffer
	inputs[0] = firstLayerInput
	outputs := mtpmState.OutputBuffer

	//Stimulate all layers, to avoid overflowing the inputs array we do the last layer separately -> (There is no next layer, no more inputs)
	for layer := 0; layer < settings.H-1; layer++ {
		//calculate outputs for this layer (reuses outputs[layer]'s backing array when possible)
		outputs[layer] = tpm_core.StimulateLayer(
			outputs[layer], inputs[layer], mtpmState.Weights[layer],
			settings.K[layer], settings.N[layer])
		//set inputs for next layer (reuses inputs[layer+1]'s backing array when possible)
		inputs[layer+1] = settings.stimulationHandlers.CreateStimulusFromLayerOutput(
			inputs[layer+1], outputs[layer],
			settings.K[layer+1], settings.N[layer+1])
	}
	//Stimulate the last layer
	outputs[settings.H-1] = tpm_core.StimulateLayer(
		outputs[settings.H-1], inputs[settings.H-1], mtpmState.Weights[settings.H-1],
		settings.K[settings.H-1], settings.N[settings.H-1])

	//Calculate the final network output
	mtpmState.NetworkOutput = tpm_core.Thau(outputs[settings.H-1], settings.K[settings.H-1])
}

// Learn updates the weights towards this machine's own output, given the other party's output.
func (mtpmState *MTPMState) Learn(settings MTPMSettings, remoteOutput int) {
	mtpmState.LearnWithOutputs(settings, mtpmState.NetworkOutput, remoteOutput)
}

// LearnWithOutputs updates the weights with the configured learning rule; output_A is the output the
// machine learns towards (tau_A) and output_B the other party's (tau_B). The rule sees the whole
// network as left by the last Stimulate (plus any attacker correction in OutputBuffer).
func (mtpmState *MTPMState) LearnWithOutputs(settings MTPMSettings, output_A, output_B int) {
	settings.learnRuleHandler.LearnNetwork(mtpmState.Network(settings), output_A, output_B)
}

// Network returns the learning rule's view of this state (shares its slices; no copy).
func (mtpmState *MTPMState) Network(settings MTPMSettings) tpm_learnRules.Network {
	return tpm_learnRules.Network{
		K: settings.K, N: settings.N, L: settings.L,
		Weights:    mtpmState.Weights,
		Inputs:     mtpmState.InputBuffer,
		Outputs:    mtpmState.OutputBuffer,
		InputIndex: settings.inputIndex,
	}
}

func GetDataSize(settings MTPMSettings) int {
	return tpm_core.GetNetworkDataSize(settings.H, settings.K, settings.N)
}

func CompareWeights(settings MTPMSettings, stateA, stateB MTPMState) bool {
	return tpm_core.CompareWeights(settings.H, settings.K, settings.N,
		stateA.Weights, stateB.Weights)
}
