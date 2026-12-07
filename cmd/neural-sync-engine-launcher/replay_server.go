package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/replay"
	"github.com/spf13/cobra"
)

var replayFlags struct {
	addr   string
	worker string
	noAuth bool
	limits replay.Limits
}

// replayServerCmd serves the replay API for the web panel. It needs no database: a replay spec carries everything.
var replayServerCmd = &cobra.Command{
	Use:   "replay-server",
	Short: "Serve the replay API for the web panel (no database needed)",
	Long: `Re-simulates single sessions on demand for the NeuralSyncTester panel (docs/api-contract.md, "Engine API").

The panel reaches it over Tailscale with a shared bearer token, read from the ENGINE_TOKEN environment variable
(never from the committed .env). Without a token it refuses to start unless --no-auth is given.`,
	Annotations: map[string]string{"skipDB": "true"},
	RunE: func(cmd *cobra.Command, args []string) error {
		token := os.Getenv("ENGINE_TOKEN")
		if token == "" && !replayFlags.noAuth {
			return errors.New("ENGINE_TOKEN is not set (use --no-auth only for local development)")
		}
		l := replayFlags.limits
		if l.MaxReplays < 1 || l.MemoryBudgetMiB < 1 || l.CheckpointEvery < 1 || l.MaxSteps < 1 {
			return fmt.Errorf("limits must be positive: %+v", l)
		}
		worker := replayFlags.worker
		if worker == "" {
			worker, _ = os.Hostname()
		}

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		manager := replay.NewManager(ctx, l)
		srv := &http.Server{
			Addr:              replayFlags.addr,
			Handler:           replay.NewHandler(manager, replay.ServerConfig{Token: token, Worker: worker}),
			ReadHeaderTimeout: 10 * time.Second,
		}
		go func() {
			<-ctx.Done()
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutdown)
		}()
		log.Printf("replay server %s on %s (auth: %v, limits: %+v)", worker, replayFlags.addr, token != "", l)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	},
}

func init() {
	f := replayServerCmd.Flags()
	d := replay.DefaultLimits
	f.StringVar(&replayFlags.addr, "addr", ":8080", "listen address; prefer the Tailscale IP, e.g. 100.x.y.z:8080")
	f.StringVar(&replayFlags.worker, "worker", os.Getenv("ENGINE_WORKER"), "engine id reported by /health (default: $ENGINE_WORKER, else the hostname)")
	f.BoolVar(&replayFlags.noAuth, "no-auth", false, "allow running without ENGINE_TOKEN (local development only)")
	f.IntVar(&replayFlags.limits.MaxReplays, "max-replays", d.MaxReplays, "replays simulating at the same time")
	f.IntVar(&replayFlags.limits.MemoryBudgetMiB, "memory-mib", d.MemoryBudgetMiB, "memory budget for kept replays, MiB")
	f.IntVar(&replayFlags.limits.CheckpointEvery, "checkpoint-every", d.CheckpointEvery, "steps between weight checkpoints")
	f.IntVar(&replayFlags.limits.MaxSteps, "max-steps", d.MaxSteps, "largest maxSteps a replay may ask for")
}
