package tpm_stimHandlers

import "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"

// scenarios holds every wiring between layers (how a layer's outputs become the next layer's inputs) by
// name. To add one: implement TPMStimulationHandlers in a new file and call Register from its init.
var scenarios = registry.New[TPMStimulationHandlers]("scenario")

// Register makes a wiring scenario available under name (canonical, stored in the database) and aliases.
func Register(name string, handler TPMStimulationHandlers, aliases ...string) {
	scenarios.Register(name, handler, aliases...)
}

// Get returns the scenario registered under name and its canonical name.
func Get(name string) (TPMStimulationHandlers, string, error) { return scenarios.Get(name) }

// Names lists the canonical names of the registered scenarios.
func Names() []string { return scenarios.Names() }
