package cmd

import (
	"fmt"
	"log"
	"path/filepath"

	config_solver "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/config_manager/solve"
	config_manager "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/config_manager/types"
	"github.com/spf13/cobra"
)

var sizeSolverCmd = &cobra.Command{
	Use:   "solve",
	Short: "(EXPERIMENTAL) Run the NeuralSyncTester config solver auxiliary tool",
	Long: `Creates valid configurations for a given size to use in NeuralSyncTester engine.
	Experimental. To use, you must recompile with you own settings.`,
	// This command is pure computation (no DB, no simulation config) — skip rootCmd's
	// Postgres provisioning/connection in PersistentPreRunE so it can run standalone.
	Annotations: map[string]string{"skipDB": "true"},
	Run: func(cmd *cobra.Command, args []string) {
		// solverOutput := config_solver.SolveSize_NoOverlap(1, 3, 0, 3)
		targetSize := 3 * 1000 // Using ruttor's 2006 thesis values in chapter 3-4 for K and N respectively
		maxLayercount := 5

		minN0 := 2
		maxN0 := targetSize / 2

		// Only combinations ending in this K are ever kept (see FilterByLastK below), so it's
		// passed straight into the overlap search to avoid enumerating and discarding a
		// combinatorially huge unconstrained result set for larger layer counts.
		lastKAmount := 3

		// Cap how many combinations are kept per layer count, keeping the ones with the
		// smallest N0/K values (search visits them in that order); trueFullOverlapCount /
		// trueParialOverlapCount record the real totals for visibility either way.
		const maxResultsPerLayerCount = 100

		var fullOverlap_solverOutput []config_solver.Combination
		var partialOverlap_solverOutput []config_solver.Combination
		var noOverlap_solverOutput []config_solver.Combination

		// Per-layer-count breakdowns, indexed the same as layerCounts (index 0 -> H=2, etc.).
		// Sum any of these yourself if you want the grand total.
		var layerCounts []int
		var trueFullOverlapPerLayer []int
		var keptFullOverlapPerLayer []int
		var trueParialOverlapPerLayer []int
		var keptPartialOverlapPerLayer []int
		var keptNoOverlapPerLayer []int

		for i := 2; i <= maxLayercount; i++ {
			layerCounts = append(layerCounts, i)

			trueFullOverlap := config_solver.CountSize_Overlap(i, targetSize, minN0, maxN0, "FULL OVERLAP", lastKAmount)
			solverOutput := config_solver.SolveSize_Overlap(i, targetSize, minN0, maxN0, "FULL OVERLAP", lastKAmount, maxResultsPerLayerCount)
			fullOverlap_solverOutput = append(fullOverlap_solverOutput, solverOutput...)
			trueFullOverlapPerLayer = append(trueFullOverlapPerLayer, trueFullOverlap)
			keptFullOverlapPerLayer = append(keptFullOverlapPerLayer, len(solverOutput))

			trueParialOverlap := config_solver.CountSize_Overlap(i, targetSize, minN0, maxN0, "PARTIAL OVERLAP", lastKAmount)
			solverOutput = config_solver.SolveSize_Overlap(i, targetSize, minN0, maxN0, "PARTIAL OVERLAP", lastKAmount, maxResultsPerLayerCount)
			partialOverlap_solverOutput = append(partialOverlap_solverOutput, solverOutput...)
			trueParialOverlapPerLayer = append(trueParialOverlapPerLayer, trueParialOverlap)
			keptPartialOverlapPerLayer = append(keptPartialOverlapPerLayer, len(solverOutput))

			solverOutput = config_solver.SolveSize_NoOverlap(i, targetSize, minN0, maxN0) //This function uses min/max Kh instead, but same values work
			noOverlap_solverOutput = append(noOverlap_solverOutput, solverOutput...)
			keptNoOverlapPerLayer = append(keptNoOverlapPerLayer, len(solverOutput))
		}
		fmt.Printf("Layer counts (H): %v\n", layerCounts)
		fmt.Printf("FULL OVERLAP: true per layer = %v, kept per layer = %v\n", trueFullOverlapPerLayer, keptFullOverlapPerLayer)
		fmt.Printf("PARTIAL OVERLAP: true per layer = %v, kept per layer = %v\n", trueParialOverlapPerLayer, keptPartialOverlapPerLayer)
		fmt.Printf("NO OVERLAP: kept per layer (before lastK filter) = %v\n", keptNoOverlapPerLayer)
		baseConfig := config_manager.BaseBatchSettings{
			Scenario:        "full_overlap",
			MaxSessionCount: 10,
			MaxIterations:   100000,
			MaxWorkerCount:  6,
			LearnRules: []string{
				// Only using random walk because of fig 3.24 on Ruttor 2006 thesis
				// "Hebbian",
				// "Anti-Hebbian",
				"Random-Walk",
			},
			// You must specify the type (e.g., []int) for these slices
			MConfigs: []int{1},
			LConfigs: []int{3},
		}

		base_filename := filepath.Join("config", "experimento_slim", "multi_layer_3k_slim")
		total_combi_count := 0

		// full/partial overlap already only contain K[H-1]==lastKAmount (enforced during the
		// search above); no_overlap doesn't take a lastK constraint, so it's still filtered here.
		fullOverlap_solverOutput_filtered := fullOverlap_solverOutput
		partialOverlap_solverOutput_filtered := partialOverlap_solverOutput
		noOverlap_solverOutput_filtered := config_solver.FilterByLastK(noOverlap_solverOutput, lastKAmount)

		baseConfig.Scenario = "full_overlap"
		output_filename := base_filename + "/" + baseConfig.Scenario + ".json"
		if err := config_solver.GenerateCombinationsConfigFile(output_filename, fullOverlap_solverOutput_filtered, baseConfig); err != nil {
			log.Fatalf("failed to write %s: %v", output_filename, err)
		}
		total_combi_count += len(fullOverlap_solverOutput_filtered)

		baseConfig.Scenario = "partial_overlap"
		output_filename = base_filename + "/" + baseConfig.Scenario + ".json"
		if err := config_solver.GenerateCombinationsConfigFile(output_filename, partialOverlap_solverOutput_filtered, baseConfig); err != nil {
			log.Fatalf("failed to write %s: %v", output_filename, err)
		}
		total_combi_count += len(partialOverlap_solverOutput_filtered)

		baseConfig.Scenario = "no_overlap"
		output_filename = base_filename + "/" + baseConfig.Scenario + ".json"
		if err := config_solver.GenerateCombinationsConfigFile(output_filename, noOverlap_solverOutput_filtered, baseConfig); err != nil {
			log.Fatalf("failed to write %s: %v", output_filename, err)
		}
		total_combi_count += len(noOverlap_solverOutput_filtered)

		fmt.Printf("Total combination count: %d\n", total_combi_count)
		fmt.Printf("Total combination count with base parameters: %d\n", total_combi_count*baseConfig.MaxSessionCount*len(baseConfig.LearnRules)*len(baseConfig.LConfigs)*len(baseConfig.MConfigs))
	},
}
