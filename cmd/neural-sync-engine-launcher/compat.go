package cmd

import (
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine/attacks"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/registry"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

// reportEngineGaps warns (without stopping) when a batch uses components that cuda-mtpm does not
// implement bit for bit, so its sessions cannot be compared one to one with cuda-mtpm.
// attackModes is nil for sync-only runs.
func reportEngineGaps(path string, settingsList []engine.MTPMSettings, attackModes []string) {
	const target = registry.EngineCudaMtpm
	gaps := map[string]bool{}
	if info, err := tpm_rng.Info(globalRNG.Name()); err != nil || !info.Meta.Supports(target) {
		gaps[fmt.Sprintf("RNG %s", globalRNG.Name())] = true
	}
	for _, s := range settingsList {
		for _, g := range s.EngineGaps(target) {
			gaps[g] = true
		}
	}
	for _, attackType := range attackModes {
		for _, g := range attacks.EngineGaps(attackType, globalTieBreak, target) {
			gaps[g] = true
		}
	}
	if len(gaps) == 0 {
		return
	}
	list := make([]string, 0, len(gaps))
	for g := range gaps {
		list = append(list, g)
	}
	sort.Strings(list)
	log.Printf("WARNING %s: not comparable session by session with %s (no bit-exact counterpart): %s",
		path, target, strings.Join(list, ", "))
}
