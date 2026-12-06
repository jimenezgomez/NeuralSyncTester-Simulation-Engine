package attacks

import (
	"reflect"
	"testing"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
)

// Tests for the behaviours aligned with cuda-mtpm (mtpm/reference.py, mtpm/csrc/swarm_pass.cu).

// singleLayerAttacker builds a one-layer attacker (K neurons, N=1 input each) with the given weights.
// With the all-ones stimulus, sigma_j = +1 if w_j > 0 else -1.
func singleLayerAttacker(t *testing.T, weights []int) (AttackSettings, *AttackerState, [][]int) {
	t.Helper()
	k := len(weights)
	settings := engine.NewMTPMSettings([]int{k}, []int{1}, 3, 1, 1, "Hebbian", "no_overlap")
	state := engine.NewMTPMState(settings)
	stimulus := make([][]int, k)
	for j, w := range weights {
		state.Weights[0][j][0] = w
		stimulus[j] = []int{1}
	}
	return AttackSettings{MTPMSettings: settings, AttackerLimit: 1}, &AttackerState{MTPMState: state}, stimulus
}

func TestFlipLowestLocalFieldTiesGoToLowestIndex(t *testing.T) {
	// |h| = 2, 1, 1, 3: neurons 1 and 2 tie for the minimum, neuron 1 must flip.
	settings, attacker, stimulus := singleLayerAttacker(t, []int{2, -1, 1, 3})
	attacker.Stimulate(settings.MTPMSettings, stimulus)
	before := append([]int(nil), attacker.OutputBuffer[0]...)

	flipLowestLocalField(settings.MTPMSettings, attacker, LowestIndexTieBreak{}, nil)

	want := append([]int(nil), before...)
	want[1] = -want[1]
	if !reflect.DeepEqual(attacker.OutputBuffer[0], want) {
		t.Fatalf("outputs after flip = %v, want %v (from %v)", attacker.OutputBuffer[0], want, before)
	}
}

func TestEncodeOutputsAsBitsIsLSBFirst(t *testing.T) {
	cases := []struct {
		sigma []int
		want  uint64
	}{
		{[]int{1, -1, -1}, 1},
		{[]int{-1, 1, -1}, 2},
		{[]int{-1, -1, 1}, 4},
		{[]int{1, 1, 1}, 7},
		{[]int{-1, -1, -1}, 0},
	}
	for _, c := range cases {
		if got := encodeOutputsAsBits(c.sigma); got != c.want {
			t.Errorf("encode(%v) = %d, want %d", c.sigma, got, c.want)
		}
		if back := decodeBitsAsOutputs(c.want, len(c.sigma)); !reflect.DeepEqual(back, c.sigma) {
			t.Errorf("decode(%d) = %v, want %v", c.want, back, c.sigma)
		}
	}
}

func votingAttackers(t *testing.T, weightSets ...[]int) (AttackSettings, []*AttackerState, [][]int) {
	t.Helper()
	var settings AttackSettings
	var stimulus [][]int
	attackers := make([]*AttackerState, len(weightSets))
	for i, w := range weightSets {
		settings, attackers[i], stimulus = singleLayerAttacker(t, w)
	}
	return settings, attackers, stimulus
}

func TestMajorityVoteMostCommonWins(t *testing.T) {
	// Patterns (+,-,-), (+,-,-), (+,+,+); all have tau = +1 so no geometric flip happens.
	settings, attackers, stimulus := votingAttackers(t, []int{1, -1, -1}, []int{2, -3, -1}, []int{1, 1, 1})
	got := getMostCommonCombination(settings, nil, attackers, stimulus, 1)
	if want := []int{1, -1, -1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("elected = %v, want %v", got, want)
	}
}

func TestMajorityVoteTieGoesToLargerPattern(t *testing.T) {
	// (+,-,-) = 1 and (+,+,+) = 7 tie with one vote each: 7 wins, whatever the attacker order.
	for _, order := range [][][]int{{{1, -1, -1}, {1, 1, 1}}, {{1, 1, 1}, {1, -1, -1}}} {
		settings, attackers, stimulus := votingAttackers(t, order...)
		got := getMostCommonCombination(settings, nil, attackers, stimulus, 1)
		if want := []int{1, 1, 1}; !reflect.DeepEqual(got, want) {
			t.Fatalf("order %v: elected = %v, want %v", order, got, want)
		}
	}
}

func TestMajorityVoteAppliesGeometricCorrectionFirst(t *testing.T) {
	// (+,+,-) has tau = -1 != output_A = +1; neuron 2 has the smallest |h| (1) and flips to (+,+,+).
	settings, attackers, stimulus := votingAttackers(t, []int{3, 2, -1})
	got := getMostCommonCombination(settings, nil, attackers, stimulus, 1)
	if want := []int{1, 1, 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("elected = %v, want %v", got, want)
	}
}

func TestIsMajorityStep(t *testing.T) {
	// 0-based steps; cuda-mtpm: (step & 1) && step >= 100. First vote at step 101 (1-based 102).
	for step, want := range map[int]bool{0: false, 1: false, 98: false, 99: false, 100: false, 101: true, 102: false, 103: true} {
		if got := isMajorityStep(step); got != want {
			t.Errorf("isMajorityStep(%d) = %v, want %v", step, got, want)
		}
	}
}

func TestAttackerSucceededIsInclusive(t *testing.T) {
	if !attackerSucceeded(294.0 / 300.0) { // exactly 0.98
		t.Error("score exactly 0.98 must count as success")
	}
	if attackerSucceeded(293.0 / 300.0) {
		t.Error("score below 0.98 must not count as success")
	}
}
