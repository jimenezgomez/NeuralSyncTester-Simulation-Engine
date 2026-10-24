package config_manager

// enumerateOverlap runs the FULL/PARTIAL OVERLAP search shared by SolveSize_Overlap and
// CountSize_Overlap, invoking visit(K, N0) for every complete combination of exactly H layers
// whose weight count (sum of K[i]*N[i]) equals targetSize. It works recursively, building K
// forward from layer 0 to H-1: N[0] is fixed to the current N0, and for i >= 1, N[i] is derived
// from K[i-1] (per overlapType) exactly as buildNFullOverlap / buildNPartialOverlap do, so the
// budget enforced here matches the actual reconstructed weight sum.
//
// lastK, if non-zero, constrains the final layer's K (K[H-1]) to that exact value instead of
// searching it freely, since callers that only care about a specific K[H-1] (e.g. via
// FilterByLastK) would otherwise discard almost all of the unconstrained result set anyway.
//
// If visit returns false, enumeration stops early (used to cap result counts without having to
// finish an otherwise combinatorially huge search).
func enumerateOverlap(H, targetSize, minN0, maxN0 int, overlapType string, lastK int, visit func(K []int, N0 int) bool) {
	if minN0 == 0 {
		minN0 = 2
	}
	if maxN0 == 0 {
		maxN0 = targetSize / 2
	}

	stopped := false

	var search func(i, N0 int, K []int, remaining int)
	search = func(i, N0 int, K []int, remaining int) {
		if stopped {
			return
		}

		if i == H {
			if remaining == 0 && !visit(K, N0) {
				stopped = true
			}
			return
		}

		if i == 0 {
			// Layer 0 always has N[0] = N0, so weight[0] = K[0]*N0.
			for K0 := 2; K0*N0 <= remaining; K0++ {
				search(1, N0, append(K, K0), remaining-K0*N0)
				if stopped {
					return
				}
			}
			return
		}

		prevK := K[i-1]
		fixLast := lastK != 0 && i == H-1

		// Each layer must have strictly fewer hidden units than the one before it (the
		// network funnels down layer over layer); without this, FULL OVERLAP in particular
		// has essentially no relationship tying Ki to prevK and explodes combinatorially.
		if overlapType == "FULL OVERLAP" {
			// N[i] = prevK regardless of Ki, so weight[i] = Ki*prevK grows monotonically.
			if fixLast {
				if lastK < prevK {
					if weight := lastK * prevK; weight <= remaining {
						search(i+1, N0, append(K, lastK), remaining-weight)
					}
				}
				return
			}
			for Ki := 2; Ki < prevK && Ki*prevK <= remaining; Ki++ {
				search(i+1, N0, append(K, Ki), remaining-Ki*prevK)
				if stopped {
					return
				}
			}
			return
		}

		// PARTIAL OVERLAP: N[i] = prevK-Ki+1, which requires Ki < prevK to stay >= 2
		// (Ki == prevK would give N[i] == 1, allowed algebraically but excluded by the
		// same strictly-decreasing-K rule as FULL OVERLAP).
		if fixLast {
			if lastK >= 2 && lastK < prevK {
				if weight := lastK * (prevK - lastK + 1); weight <= remaining {
					search(i+1, N0, append(K, lastK), remaining-weight)
				}
			}
			return
		}
		for Ki := 2; Ki < prevK; Ki++ {
			Ni := prevK - Ki + 1
			weight := Ki * Ni
			if weight <= remaining {
				search(i+1, N0, append(K, Ki), remaining-weight)
				if stopped {
					return
				}
			}
		}
	}

	for N0 := minN0; N0 <= maxN0; N0++ {
		search(0, N0, []int{}, targetSize)
		if stopped {
			return
		}
	}
}

// SolveSize_Overlap returns up to maxResults (K, N) combinations found by enumerateOverlap, in
// ascending order of (N0, K[0], K[1], ...) since that's the order the search visits them in.
// maxResults == 0 means unlimited (see CountSize_Overlap to check the population size first).
func SolveSize_Overlap(H, targetSize, minN0, maxN0 int, overlapType string, lastK, maxResults int) []Combination {
	var results []Combination

	enumerateOverlap(H, targetSize, minN0, maxN0, overlapType, lastK, func(K []int, N0 int) bool {
		KCopy := make([]int, H)
		copy(KCopy, K)
		var N []int
		switch overlapType {
		case "FULL OVERLAP":
			N = buildNFullOverlap(KCopy, N0)
		case "PARTIAL OVERLAP":
			N = buildNPartialOverlap(KCopy, N0)
		}
		results = append(results, Combination{K: KCopy, N: N})
		return maxResults <= 0 || len(results) < maxResults
	})

	return results
}

// CountSize_Overlap reports how many (K, N) combinations satisfy the same constraints as
// SolveSize_Overlap, without materializing them. Use it to check the true population size before
// deciding on a maxResults cap for SolveSize_Overlap.
func CountSize_Overlap(H, targetSize, minN0, maxN0 int, overlapType string, lastK int) int {
	count := 0

	enumerateOverlap(H, targetSize, minN0, maxN0, overlapType, lastK, func(K []int, N0 int) bool {
		count++
		return true
	})

	return count
}
