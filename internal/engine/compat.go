package engine

import (
	"fmt"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_learnRules"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_stimHandlers"
)

// EngineGaps lists the components of these settings that `engine` (e.g. registry.EngineCudaMtpm) does not
// implement bit for bit, so results cannot be compared session by session. Empty means comparable.
func (s MTPMSettings) EngineGaps(engine string) []string {
	var gaps []string
	if info, err := tpm_learnRules.Info(s.LearnRule); err != nil || !info.Meta.Supports(engine) {
		gaps = append(gaps, fmt.Sprintf("learning rule %s", s.LearnRule))
	}
	if info, err := tpm_stimHandlers.Info(s.Scenario); err != nil || !info.Meta.Supports(engine) {
		gaps = append(gaps, fmt.Sprintf("scenario %s", s.Scenario))
	}
	return gaps
}
