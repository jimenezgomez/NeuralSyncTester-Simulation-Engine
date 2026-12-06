package attacks

import (
	"time"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

type AttackSettings struct {
	engine.MTPMSettings
	AttackerLimit int
	AttackType    string
	TieBreak      TieBreaker // geometric correction tie-break; nil means DefaultTieBreak
}

// tieBreaker returns the configured strategy, or the default one.
func (s *AttackSettings) tieBreaker() TieBreaker {
	if s.TieBreak == nil {
		t, _ := GetTieBreaker(DefaultTieBreak)
		return t
	}
	return s.TieBreak
}

type AttackerState struct {
	engine.MTPMState
	attackerScore float64 //The score based on the attack type
	weightOverlap float64 //The score based on the dot product

}

type AttackInstance struct {
	*engine.SimulationInstance
	attackerCount  int
	attackerStates []*AttackerState
	attackerExec   AttackExec
	attackerCheck  AttackCheck
	rng            tpm_rng.SessionRNG // the session's randomness (auxiliary draws such as random tie-breaks)
}

// newAttackers creates `count` attackers whose initial weights come from rng, attacker p being machine
// tpm_rng.FirstAttackerMachine + p as in cuda-mtpm.
func newAttackers(settings engine.MTPMSettings, rng tpm_rng.SessionRNG, count int) []*AttackerState {
	attackers := make([]*AttackerState, count)
	for p := range attackers {
		attackers[p] = &AttackerState{MTPMState: engine.NewMTPMStateFrom(settings, rng, tpm_rng.FirstAttackerMachine+p)}
	}
	return attackers
}

type AttackResult struct {
	Settings            AttackSettings
	RNG                 engine.RNGInfo
	FinalState          engine.SimulationInstance
	AttackerOverlaps    []float64
	BestAttackerOverlap float64
	BestAttackerScore   float64
	AttackerScores      []float64 // score of every attacker, attacker p = machine 2+p (cuda-mtpm's overlap)
	SuccessfulAttackers int       // attackers with score >= ATTACKER_SCORE_THRESHOLD (per-attacker success rate = this / AttackerLimit)
	SessionStatus       string
	StartTime           time.Time
	EndTime             time.Time
}

type AttackExec func(settings *AttackSettings, sessionState *AttackInstance, output_A, output_B int, input_stimulus [][]int)

type AttackCheck func(settings *AttackSettings, sessionState *AttackInstance) int
