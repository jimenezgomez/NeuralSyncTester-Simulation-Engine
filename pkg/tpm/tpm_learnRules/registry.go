package tpm_learnRules

import "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"

// Network is everything a learning rule may look at, for one machine on one learning step. Slices are
// indexed by layer (0 = first). All values are from the forward pass of this step, before any update;
// Outputs may hold an attacker's corrected last layer.
type Network struct {
	K, N    []int     // neurons and inputs per neuron, per layer
	L       int       // weights are clipped to [-L, L]
	Weights [][][]int // [layer][neuron][input]; the rule updates them in place
	Inputs  [][][]int // [layer][neuron][input]; layer 0 = public stimulus, layer l = outputs of layer l-1
	Outputs [][]int   // [layer][neuron] sigma
	// InputIndex(l, j, k) is the neuron of layer l-1 whose output feeds input k of neuron j in layer
	// l >= 1 (the wiring). With it a rule can walk links downstream, e.g. to propagate targets from the
	// last layer back. nil if the wiring scenario does not provide it.
	InputIndex func(l, j, k int) int
}

// NetworkLearnRule updates a whole network at once. outputA is the output tau the machine learns
// towards (tau_A); outputB is the other party's (tau_B). Use it for rules where a layer's update
// depends on other layers (e.g. targets propagated from downstream); classic rules that update each
// layer on its own implement TPMLearnRuleHandler and are adapted by PerLayer.
type NetworkLearnRule interface {
	LearnNetwork(net Network, outputA, outputB int)
}

// PerLayer applies a layer rule to every layer independently: the classic MTPM learning, where every
// layer uses the same rule with the network outputs (as cuda-mtpm).
type PerLayer struct{ Rule TPMLearnRuleHandler }

func (p PerLayer) LearnNetwork(net Network, outputA, outputB int) {
	for layer := range net.K {
		p.Rule.TPMLearnLayer(net.K[layer], net.N[layer], net.L,
			net.Weights[layer], net.Inputs[layer], net.Outputs[layer], outputA, outputB)
	}
}

// rules holds every learning rule by name. To add one: implement TPMLearnRuleHandler (per layer) or
// NetworkLearnRule (whole network) in a new file and register it from that file's init function.
var rules = registry.New[NetworkLearnRule]("learning rule")

// Register makes a per-layer rule available under name (canonical, stored in the database).
func Register(name string, rule TPMLearnRuleHandler, meta registry.Meta) {
	rules.Register(name, PerLayer{Rule: rule}, meta)
}

// RegisterNetwork makes a whole-network rule available under name (canonical, stored in the database).
func RegisterNetwork(name string, rule NetworkLearnRule, meta registry.Meta) {
	rules.Register(name, rule, meta)
}

// Get returns the learning rule registered under name and its canonical name.
func Get(name string) (NetworkLearnRule, string, error) { return rules.Get(name) }

// Info returns a rule's canonical name and metadata (e.g. whether cuda-mtpm implements it).
func Info(name string) (registry.Info, error) { return rules.Info(name) }

// List returns every rule's canonical name and metadata.
func List() []registry.Info { return rules.List() }

// Names lists the canonical names of the registered learning rules.
func Names() []string { return rules.Names() }
