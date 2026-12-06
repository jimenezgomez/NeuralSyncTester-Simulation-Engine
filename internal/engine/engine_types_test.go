package engine

import "testing"

// Every name the former switches accepted must still resolve, to the same canonical name.
func TestSettingsNamesBackwardCompatible(t *testing.T) {
	rules := map[string]string{
		"Hebbian": "HEBBIAN", "HEBBIAN": "HEBBIAN",
		"ANTI-HEBBIAN": "ANTI-HEBBIAN", "ANTIHEBBIAN": "ANTI-HEBBIAN", "anti hebbian": "ANTI-HEBBIAN",
		"Random-Walk": "RANDOM-WALK", "RANDOM": "RANDOM-WALK", "RANDOMWALK": "RANDOM-WALK", "random walk": "RANDOM-WALK",
	}
	scenarios := map[string]string{
		"no_overlap": "NO_OVERLAP", "NO OVERLAP": "NO_OVERLAP",
		"partial_overlap": "PARTIAL_OVERLAP", "PARTIAL OVERLAP": "PARTIAL_OVERLAP",
		"PARTIALLY_CONNECTED": "PARTIAL_OVERLAP", "partially connected": "PARTIAL_OVERLAP",
		"full_overlap": "FULL_OVERLAP", "FULL OVERLAP": "FULL_OVERLAP",
		"FULLY_CONNECTED": "FULL_OVERLAP", "fully connected": "FULL_OVERLAP",
	}
	for rule, wantRule := range rules {
		for scenario, wantScenario := range scenarios {
			s, err := NewMTPMSettingsChecked([]int{3}, []int{4}, 3, 1, 1, rule, scenario)
			if err != nil || s.LearnRule != wantRule || s.Scenario != wantScenario {
				t.Errorf("(%q, %q) -> (%q, %q, %v); want (%q, %q)", rule, scenario, s.LearnRule, s.Scenario, err, wantRule, wantScenario)
			}
		}
	}
	if _, err := NewMTPMSettingsChecked([]int{3}, []int{4}, 3, 1, 1, "OJA", "no_overlap"); err == nil {
		t.Error("unknown learning rule must fail")
	}
	if _, err := NewMTPMSettingsChecked([]int{3}, []int{4}, 3, 1, 1, "HEBBIAN", "random_overlap"); err == nil {
		t.Error("unknown scenario must fail")
	}
}
