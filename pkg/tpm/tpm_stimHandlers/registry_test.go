package tpm_stimHandlers

import "testing"

// layouts gives a valid (K_prev, K, N) for each registered scenario.
var layouts = map[string][3]int{
	"NO_OVERLAP":      {12, 4, 3}, // K_prev = N*K
	"PARTIAL_OVERLAP": {7, 3, 5},  // N = K_prev - K + 1
	"FULL_OVERLAP":    {5, 4, 5},  // N = K_prev
}

// InputIndex must describe exactly the wiring CreateStimulusFromLayerOutput implements.
func TestInputIndexMatchesWiring(t *testing.T) {
	for _, name := range Names() {
		handler, _, _ := Get(name)
		indexer, ok := handler.(InputIndexer)
		if !ok {
			t.Errorf("%s does not implement InputIndexer", name)
			continue
		}
		layout, ok := layouts[name]
		if !ok {
			t.Errorf("%s: add a layout to this test", name)
			continue
		}
		kPrev, k, n := layout[0], layout[1], layout[2]
		outputs := make([]int, kPrev)
		for i := range outputs {
			outputs[i] = 100 + i // distinct values identify the source neuron
		}
		inputs := handler.CreateStimulusFromLayerOutput(nil, outputs, k, n)
		for j := 0; j < k; j++ {
			for i := 0; i < n; i++ {
				if src := indexer.InputIndex(n, j, i); outputs[src] != inputs[j][i] {
					t.Errorf("%s: InputIndex(%d,%d,%d) = %d, wiring uses output %d", name, n, j, i, src, inputs[j][i]-100)
				}
			}
		}
	}
}
