# Replay server

`replay-server` re-simulates one session on demand for the NeuralSyncTester panel. It needs no database: the
panel sends a replay spec (network, RNG, seed, session index, step limit) built from the catalog row. API:
NeuralSyncTester `docs/api-contract.md`, "Engine API"; code: `internal/replay`.

First version: **sync replays only** (`attack` must be null, else `422 unsupported`). A replay ends exactly as
the batch engine and cuda-mtpm (tests: `go test ./internal/replay`, against `internal/engine/cudaparity`'s
golden sessions and `sync.SimulateTrackedSync`).

## Run

```sh
go build -o simulation-engine .
export ENGINE_TOKEN=<shared token, same as the panel's ENGINE_TOKEN>   # never in the committed .env
./simulation-engine replay-server --addr <tailscale-ip>:8080 --worker nst-engine
```

Flags: `--max-replays 2`, `--memory-mib 2048`, `--checkpoint-every 1000`, `--max-steps 1000000` (defaults from
the benchmark, `internal/engine/replaybench`). Without `ENGINE_TOKEN` it refuses to start unless `--no-auth`
(local development only). Check it: `curl -H "Authorization: Bearer $ENGINE_TOKEN" http://<ip>:8080/health`.

## systemd (engine PC)

`/etc/systemd/system/nst-engine.service`, with the token in `/etc/nst-engine.env` (`ENGINE_TOKEN=...`, mode 600):

```ini
[Unit]
Description=NeuralSyncTester replay engine
After=network-online.target tailscaled.service
Wants=network-online.target

[Service]
EnvironmentFile=/etc/nst-engine.env
WorkingDirectory=/opt/nst/SimulationEngine
ExecStart=/opt/nst/SimulationEngine/simulation-engine replay-server --addr 100.116.175.93:8080 --worker nst-engine
Restart=on-failure
User=nst

[Install]
WantedBy=multi-user.target
```

## Memory and cost

Per replay it keeps the per-step summary (11 bytes per step: ~11 MB at 10⁶ steps) and an int8 checkpoint of A
and B every `checkpoint-every` steps; frames are recomputed from the nearest checkpoint (≤ 1,000 steps). Finished
replays are evicted least recently read first when a new one needs room. Measured locally: an unsynced
1,000,000-step session of a 306-weight network takes 2.6 s; its full summary is ~21 MB of JSON, so clients should
follow `/live` or ask `/summary?from=` for the tail.
