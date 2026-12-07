// Package replay re-simulates one session on demand, step by step, for the web panel: it keeps a per-step
// summary of every step, checkpoints of the weights, and recomputes full frames (weights, inputs, sigmas) from
// the nearest checkpoint. Contract: NeuralSyncTester docs/api-contract.md, "Engine API".
package replay

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

// Spec says which session to replay: network, randomness and step limit. It needs no bucket: the panel builds it
// from a catalog row, or by hand to compare variants of a session.
type Spec struct {
	Network  NetworkSpec       `json:"network"`
	RNG      RNGSpec           `json:"rng"`
	MaxSteps int               `json:"maxSteps"`
	Attack   *AttackSpec       `json:"attack"`
	Label    map[string]string `json:"label,omitempty"`
}

type NetworkSpec struct {
	K        []int  `json:"K"`
	N        []int  `json:"N"`
	L        int    `json:"L"`
	M        int    `json:"M"`
	Scenario string `json:"scenario"`
	Rule     string `json:"rule"`
	// HiddenRule is cuda-mtpm's hidden_rule; only "classic" (or empty) exists in this engine.
	HiddenRule string `json:"hiddenRule,omitempty"`
}

type RNGSpec struct {
	Generator string `json:"generator"`
	// Seed is a decimal uint64 (JSON numbers cannot hold it).
	Seed    string `json:"seed"`
	Session int64  `json:"session"`
}

type AttackSpec struct {
	Type           string  `json:"type"`
	Attackers      int     `json:"attackers"`
	SuccessOverlap float64 `json:"successOverlap"`
	MajorityWait   *int    `json:"majorityWait"`
	TieBreak       string  `json:"tieBreak"`
}

// SpecError is a spec the engine refuses: Unsupported (HTTP 422) when it is well formed but asks for something this
// engine cannot replay, otherwise malformed (HTTP 400).
type SpecError struct {
	Unsupported bool
	Msg         string
}

func (e *SpecError) Error() string { return e.Msg }

func malformed(format string, a ...any) error {
	return &SpecError{Msg: fmt.Sprintf(format, a...)}
}

func unsupported(format string, a ...any) error {
	return &SpecError{Unsupported: true, Msg: fmt.Sprintf(format, a...)}
}

// IsUnsupported reports whether err is a SpecError for a well-formed but unsupported spec.
func IsUnsupported(err error) bool {
	var se *SpecError
	return errors.As(err, &se) && se.Unsupported
}

// resolved is a validated spec, ready to simulate.
type resolved struct {
	settings engine.MTPMSettings
	source   engine.SessionSource
	total    int // weights per machine
}

// resolve validates spec against the engine's components and limits.
func resolve(spec Spec, limits Limits) (r resolved, err error) {
	n := spec.Network
	if len(n.K) == 0 || len(n.K) != len(n.N) {
		return r, malformed("network: K and N need one entry per layer (got %d and %d)", len(n.K), len(n.N))
	}
	for l := range n.K {
		if n.K[l] < 1 || n.N[l] < 1 {
			return r, malformed("network: K and N must be positive (layer %d: K %d, N %d)", l, n.K[l], n.N[l])
		}
	}
	if n.L < 1 || n.L > 127 { // checkpoints keep weights as int8
		return r, malformed("network: L must be in 1..127 (got %d)", n.L)
	}
	if n.M < 1 {
		return r, malformed("network: M must be positive (got %d)", n.M)
	}
	if h := strings.ToLower(strings.TrimSpace(n.HiddenRule)); h != "" && h != "classic" {
		return r, unsupported("hidden rule %q is not implemented in this engine (only classic)", n.HiddenRule)
	}
	if spec.Attack != nil {
		return r, unsupported("attack replays are not implemented yet (sync replays only)")
	}
	if spec.MaxSteps < 1 {
		return r, malformed("maxSteps must be positive (got %d)", spec.MaxSteps)
	}
	if spec.MaxSteps > limits.MaxSteps {
		return r, unsupported("maxSteps %d is above this engine's limit %d", spec.MaxSteps, limits.MaxSteps)
	}

	settings, err := engine.NewMTPMSettingsChecked(n.K, n.N, n.L, n.M, len(n.K), n.Rule, n.Scenario)
	if err != nil {
		return r, unsupported("%v", err)
	}
	gen, err := tpm_rng.Get(spec.RNG.Generator)
	if err != nil {
		return r, unsupported("%v", err)
	}
	if !gen.Seeded() {
		return r, unsupported("generator %s is not seeded: its sessions cannot be replayed", gen.Name())
	}
	if err := gen.ValidateInputRange(n.M); err != nil {
		return r, unsupported("%v", err)
	}
	seed, err := strconv.ParseUint(strings.TrimSpace(spec.RNG.Seed), 10, 64)
	if err != nil {
		return r, malformed("rng.seed must be a decimal uint64 string (got %q)", spec.RNG.Seed)
	}
	if spec.RNG.Session < 0 {
		return r, malformed("rng.session must be >= 0 (got %d)", spec.RNG.Session)
	}

	r = resolved{
		settings: settings,
		source:   engine.SessionSource{Generator: gen, Seed: seed, Session: spec.RNG.Session},
		total:    engine.GetDataSize(settings),
	}
	// Wiring handlers assume consistent layer sizes and panic otherwise: try one step before accepting the spec.
	if err := r.dryRun(); err != nil {
		return resolved{}, malformed("network cannot be simulated: %v", err)
	}
	if need := estimateBytes(spec.MaxSteps, limits.CheckpointEvery, r.total); need > limits.budgetBytes() {
		return resolved{}, unsupported("replay needs about %d MiB, above the memory budget of %d MiB",
			need>>20, limits.MemoryBudgetMiB)
	}
	return r, nil
}

func (r resolved) dryRun() (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%v", p)
		}
	}()
	rng := r.source.RNG()
	a := engine.NewMTPMStateFrom(r.settings, rng, tpm_rng.MachineA)
	in := rng.Stimulus(nil, 0, r.settings.K[0], r.settings.N[0], r.settings.M)
	a.Stimulate(r.settings, in)
	return nil
}
