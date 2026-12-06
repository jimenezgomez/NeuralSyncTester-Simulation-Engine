package tpm_stimHandlers

import "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"

// InputIndexer is optionally implemented by a wiring scenario to expose its wiring as an index map:
// InputIndex(n_l, j, k) is the neuron of layer l-1 whose output feeds input k of neuron j in layer l
// (n_l = inputs per neuron of layer l). It must agree with CreateStimulusFromLayerOutput. Whole-network
// learning rules use it to walk links downstream (cuda-mtpm: input_index).
type InputIndexer interface {
	InputIndex(n_l, j, k int) int
}

// scenarios holds every wiring between layers (how a layer's outputs become the next layer's inputs) by
// name. To add one: implement TPMStimulationHandlers (and ideally InputIndexer) in a new file and call
// Register from its init.
var scenarios = registry.New[TPMStimulationHandlers]("scenario")

// Register makes a wiring scenario available under name (canonical, stored in the database).
func Register(name string, handler TPMStimulationHandlers, meta registry.Meta) {
	scenarios.Register(name, handler, meta)
}

// Get returns the scenario registered under name and its canonical name.
func Get(name string) (TPMStimulationHandlers, string, error) { return scenarios.Get(name) }

// Info returns a scenario's canonical name and metadata (e.g. whether cuda-mtpm implements it).
func Info(name string) (registry.Info, error) { return scenarios.Info(name) }

// List returns every scenario's canonical name and metadata.
func List() []registry.Info { return scenarios.List() }

// Names lists the canonical names of the registered scenarios.
func Names() []string { return scenarios.Names() }
