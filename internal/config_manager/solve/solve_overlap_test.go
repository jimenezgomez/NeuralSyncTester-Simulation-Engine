package config_manager

import "testing"

// weightSum computes the true network size for a combination: sum(K[i]*N[i]).
// This is the quantity SolveSize_Overlap and SolveSize_NoOverlap are supposed to
// pin to targetSize. The bug fixed alongside this test was that SolveSize_Overlap's
// internal search budget tracked a different (compounding-product) quantity that
// doesn't equal sum(K[i]*N[i]) once N is reconstructed from K via the overlap
// formulas, so every returned combination silently missed the target size.
func weightSum(c Combination) int {
	total := 0
	for i := range c.K {
		total += c.K[i] * c.N[i]
	}
	return total
}

// Small targetSize/ranges on purpose: this test only exercises the algebraic invariant
// (sum(K[i]*N[i]) == targetSize, N[i] >= 1, K[i] >= 2, K strictly decreasing across layers),
// not the solver's real-world search space (H up to 5, targetSize=3000), which is
// combinatorially large and belongs in a manual/benchmark run, not a unit test.
// targetSize=60 is the smallest value for which both overlap types have any H=3 solution
// once K must strictly decrease layer over layer (a chain of length 3 needs K values at
// least 4,3,2, which alone costs more than a targetSize of 40 can fit).
func TestSolveSize_Overlap_MatchesTargetSize(t *testing.T) {
	targetSize := 60
	minN0, maxN0 := 2, targetSize/2

	for _, overlapType := range []string{"FULL OVERLAP", "PARTIAL OVERLAP"} {
		for H := 2; H <= 3; H++ {
			combos := SolveSize_Overlap(H, targetSize, minN0, maxN0, overlapType, 0, 0)
			if len(combos) == 0 {
				t.Fatalf("%s H=%d: expected at least one combination, got 0", overlapType, H)
			}
			for _, c := range combos {
				if len(c.K) != H || len(c.N) != H {
					t.Fatalf("%s H=%d: combination has wrong length K=%v N=%v", overlapType, H, c.K, c.N)
				}
				if sum := weightSum(c); sum != targetSize {
					t.Errorf("%s H=%d: K=%v N=%v sum(K*N)=%d, want %d", overlapType, H, c.K, c.N, sum, targetSize)
				}
				for i, n := range c.N {
					if n < 1 {
						t.Errorf("%s H=%d: N[%d]=%d < 1 in K=%v N=%v", overlapType, H, i, n, c.K, c.N)
					}
				}
				for i, k := range c.K {
					if k < 2 {
						t.Errorf("%s H=%d: K[%d]=%d < 2 in K=%v N=%v", overlapType, H, i, k, c.K, c.N)
					}
					if i > 0 && k >= c.K[i-1] {
						t.Errorf("%s H=%d: K[%d]=%d not strictly less than K[%d]=%d in K=%v", overlapType, H, i, k, i-1, c.K[i-1], c.K)
					}
				}
			}
		}
	}
}

// A fixed lastK must behave like unconstrained search filtered down to K[H-1]==lastK
// afterward: same invariant, but only combinations ending in that exact K. This is the
// path solve_size.go relies on to avoid enumerating (and discarding) combinatorially
// huge unconstrained result sets before filtering.
func TestSolveSize_Overlap_FixedLastK(t *testing.T) {
	targetSize := 60
	minN0, maxN0 := 2, targetSize/2
	lastK := 3

	for _, overlapType := range []string{"FULL OVERLAP", "PARTIAL OVERLAP"} {
		for H := 2; H <= 3; H++ {
			fixed := SolveSize_Overlap(H, targetSize, minN0, maxN0, overlapType, lastK, 0)
			unconstrained := SolveSize_Overlap(H, targetSize, minN0, maxN0, overlapType, 0, 0)

			wantCount := 0
			for _, c := range unconstrained {
				if c.K[len(c.K)-1] == lastK {
					wantCount++
				}
			}
			if len(fixed) != wantCount {
				t.Errorf("%s H=%d: fixed lastK produced %d combos, unconstrained+filter produced %d", overlapType, H, len(fixed), wantCount)
			}

			for _, c := range fixed {
				if last := c.K[len(c.K)-1]; last != lastK {
					t.Errorf("%s H=%d: K[H-1]=%d, want %d (K=%v)", overlapType, H, last, lastK, c.K)
				}
				if sum := weightSum(c); sum != targetSize {
					t.Errorf("%s H=%d: K=%v N=%v sum(K*N)=%d, want %d", overlapType, H, c.K, c.N, sum, targetSize)
				}
				for i := 1; i < len(c.K); i++ {
					if c.K[i] >= c.K[i-1] {
						t.Errorf("%s H=%d: K[%d]=%d not strictly less than K[%d]=%d in K=%v", overlapType, H, i, c.K[i], i-1, c.K[i-1], c.K)
					}
				}
			}
		}
	}
}

// CountSize_Overlap must agree with len(SolveSize_Overlap(..., maxResults=0)) since both walk the
// same enumerateOverlap search — one just counts instead of materializing Combinations.
func TestCountSize_Overlap_MatchesUncappedSolve(t *testing.T) {
	targetSize := 60
	minN0, maxN0 := 2, targetSize/2

	for _, overlapType := range []string{"FULL OVERLAP", "PARTIAL OVERLAP"} {
		for H := 2; H <= 3; H++ {
			for _, lastK := range []int{0, 3} {
				got := CountSize_Overlap(H, targetSize, minN0, maxN0, overlapType, lastK)
				want := len(SolveSize_Overlap(H, targetSize, minN0, maxN0, overlapType, lastK, 0))
				if got != want {
					t.Errorf("%s H=%d lastK=%d: CountSize_Overlap=%d, len(SolveSize_Overlap)=%d", overlapType, H, lastK, got, want)
				}
			}
		}
	}
}

// maxResults must stop the search early rather than generating everything and truncating, so a
// cap smaller than the true population still returns exactly maxResults valid combinations.
func TestSolveSize_Overlap_MaxResultsCap(t *testing.T) {
	targetSize := 60
	minN0, maxN0 := 2, targetSize/2
	overlapType := "FULL OVERLAP"
	H := 3

	total := CountSize_Overlap(H, targetSize, minN0, maxN0, overlapType, 0)
	cap := total / 2
	if cap < 1 {
		t.Fatalf("test setup: total=%d too small to exercise a cap", total)
	}

	capped := SolveSize_Overlap(H, targetSize, minN0, maxN0, overlapType, 0, cap)
	if len(capped) != cap {
		t.Errorf("maxResults=%d: got %d combinations, want exactly %d", cap, len(capped), cap)
	}
	for _, c := range capped {
		if sum := weightSum(c); sum != targetSize {
			t.Errorf("K=%v N=%v sum(K*N)=%d, want %d", c.K, c.N, sum, targetSize)
		}
	}
}

// SolveSize_NoOverlap already had the correct invariant before this fix (verified
// manually against generated output); kept here as a small regression guard.
func TestSolveSize_NoOverlap_MatchesTargetSize(t *testing.T) {
	targetSize := 40
	minKh, maxKh := 2, targetSize/2

	for H := 2; H <= 3; H++ {
		combos := SolveSize_NoOverlap(H, targetSize, minKh, maxKh)
		if len(combos) == 0 {
			t.Fatalf("NoOverlap H=%d: expected at least one combination, got 0", H)
		}
		for _, c := range combos {
			if sum := weightSum(c); sum != targetSize {
				t.Errorf("NoOverlap H=%d: K=%v N=%v sum(K*N)=%d, want %d", H, c.K, c.N, sum, targetSize)
			}
		}
	}
}
