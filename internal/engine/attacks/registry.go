package attacks

import (
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

// AttackFactory builds an attack (its attackers plus its AttackExec/AttackCheck) for one session.
// Attackers must take their initial weights from rng, attacker p as machine tpm_rng.FirstAttackerMachine+p,
// so seeded sessions stay reproducible.
type AttackFactory func(settings AttackSettings, simulationInstance *engine.SimulationInstance, rng tpm_rng.SessionRNG) AttackInstance

// attackTypes holds every attack by name. To add an attack: write its factory, exec and check functions
// in a new file and call RegisterAttack from that file's init function.
var attackTypes = registry.New[AttackFactory]("attack type")

// RegisterAttack makes an attack available under name (canonical, stored in the database).
func RegisterAttack(name string, factory AttackFactory, meta registry.Meta) {
	attackTypes.Register(name, factory, meta)
}

// AttackInfo returns an attack's canonical name and metadata (e.g. whether cuda-mtpm implements it).
func AttackInfo(name string) (registry.Info, error) { return attackTypes.Info(name) }

// AttackList returns every attack's canonical name and metadata.
func AttackList() []registry.Info { return attackTypes.List() }

// GetAttack returns the factory registered under name and the attack's canonical name.
func GetAttack(name string) (AttackFactory, string, error) { return attackTypes.Get(name) }

// AttackNames lists the canonical names of the registered attacks.
func AttackNames() []string { return attackTypes.Names() }
