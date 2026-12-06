package tpm_learnRules

import "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"

// rules holds every learning rule by name. To add a rule: implement TPMLearnRuleHandler in a new file
// and call Register from that file's init function.
var rules = registry.New[TPMLearnRuleHandler]("learning rule")

// Register makes a learning rule available under name (canonical, stored in the database) and aliases.
func Register(name string, rule TPMLearnRuleHandler, aliases ...string) {
	rules.Register(name, rule, aliases...)
}

// Get returns the learning rule registered under name and its canonical name.
func Get(name string) (TPMLearnRuleHandler, string, error) { return rules.Get(name) }

// Names lists the canonical names of the registered learning rules.
func Names() []string { return rules.Names() }
