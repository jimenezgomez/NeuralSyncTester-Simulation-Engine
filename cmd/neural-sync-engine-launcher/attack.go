package cmd

import (
	"fmt"
	"log"

	config_manager "github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/config_manager/load"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/dbmanager"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/endpoints"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine/attacks"
	_ "github.com/lib/pq"
	"github.com/spf13/cobra"
)

const defaultTrackingBufferSize = 256

var attackCmd = &cobra.Command{
	Use:   "attack",
	Short: "Run attacks simulations in CLI mode (no Endpoints available)",
	Run: func(cmd *cobra.Command, args []string) {

		go endpoints.RunServerMode(GlobalSimulationConfig, GlobalTrackingConfig, queryManager, sessionManager)

		fmt.Println("Using config directory: ", GlobalSimulationConfig.BatchPath)
		batchGroup, err := config_manager.ScanAndLoadBatchSettings_Combo(GlobalSimulationConfig.BatchPath)
		if err != nil {
			log.Fatalf("Error occurred: %v", err)
		}
		for _, batchCollected := range batchGroup {
			if batchCollected.Err != nil {
				continue
			}

			logMsg := fmt.Sprintf("File Path: %s \nConfigurations loaded: %d\n", batchCollected.Path, len(batchCollected.SettingsList))
			// err = pb.PushNote(devs[0].Iden, fmt.Sprintf("Starting simulations for config file %s", filepath.Base(batchCollected.Path)), logMsg)
			if err != nil {
				panic(err)
			}
			fmt.Println(logMsg)
			if err := validateSettingsForRNG(batchCollected.Path, batchCollected.SettingsList); err != nil {
				log.Fatal(err)
			}
			reportEngineGaps(batchCollected.Path, batchCollected.SettingsList, GlobalSimulationConfig.AttackModes)
			for _, mtpmSettings := range batchCollected.SettingsList {
				simulationPool.Go(func() { RunInstance(mtpmSettings) })
			}
		}

		simulationPool.Wait()
		if pbClient != nil {
			err = pbClient.PushNote(pbDevices[0].Iden, "All config files have finished", "All files have finished simulating attacks.")
			if err != nil {
				log.Print("Error on PB push:", err)
			}
		}
		fmt.Println("All configuration files finished.")
		// if err := simulationPool.Wait(); err != nil {
		// 	log.Fatalf("Error occurred: %v", err)
		// }

		// trackedState.Subscribe(ch)
		// defer trackedState.Unsubscribe(ch)
		// for msg := range ch {
		// 	var snapshot engine.SimulationInstance
		// 	if err := json.Unmarshal(msg, &snapshot); err != nil {
		// 		fmt.Println("failed to unmarshal snapshot:", err)
		// 		continue
		// 	}

		// 	fmt.Printf("%s\n", trackedState.StartTime.Format(time.ANSIC))
		// 	fmt.Printf("%s", snapshot.PrettyPrint())
		// }

	},
}

// validateSettingsForRNG checks that the configured generator supports every configuration's input range.
func validateSettingsForRNG(path string, settingsList []engine.MTPMSettings) error {
	for _, s := range settingsList {
		if err := globalRNG.ValidateInputRange(s.M); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return nil
}

func RunInstance(settings engine.MTPMSettings) {
	trackedState := engine.NewTrackedSession(settings, GlobalSimulationConfig.SyncRepetitions, defaultTrackingBufferSize) //Move outside and maybe new type for attacks?
	sessionManager.AddMTPM(trackedState.UID, trackedState)
	defer sessionManager.DeleteMTPM(trackedState.UID)

	for _, attack_type := range GlobalSimulationConfig.AttackModes {
		for i := 0; i < GlobalSimulationConfig.SyncRepetitions; i++ {
			// Repetition i is session i: every attack type faces the same A/B sessions (paired comparison).
			source := engine.SessionSource{Generator: globalRNG, Seed: GlobalSimulationConfig.RNG.Seed, Session: int64(i)}
			result := attacks.RunTrackedAttack(trackedState, attack_type, globalTieBreak, source, GlobalSimulationConfig, GlobalTrackingConfig)
			sessionLog, err := dbmanager.NewAttackSessionLog(result)
			if err != nil {
				panic("Fatal error when creating a new attack session log: " + err.Error())
			}
			attDataManager.Add(sessionLog)
			trackedState.AddProgress()
		}
	}

}
