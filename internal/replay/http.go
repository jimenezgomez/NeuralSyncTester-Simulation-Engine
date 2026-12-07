package replay

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine/attacks"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_learnRules"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_stimHandlers"
)

// Contract is the engine API version; the panel reports "incompatible" when it expects another.
const Contract = "1"

// ServerConfig configures the HTTP API.
type ServerConfig struct {
	Token  string // shared bearer token; empty disables the check (local development only)
	Worker string // this engine's id, reported by /health
	// LivePoll is how often /live looks for new steps; PingEvery how often it sends a keep-alive.
	LivePoll, PingEvery time.Duration
}

// NewHandler serves the engine API (NeuralSyncTester docs/api-contract.md, "Engine API").
func NewHandler(m *Manager, cfg ServerConfig) http.Handler {
	if cfg.LivePoll <= 0 {
		cfg.LivePoll = 250 * time.Millisecond
	}
	if cfg.PingEvery <= 0 {
		cfg.PingEvery = 15 * time.Second
	}
	s := &server{m: m, cfg: cfg}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("POST /replays", s.create)
	mux.HandleFunc("GET /replays/{id}", s.withReplay(s.status))
	mux.HandleFunc("GET /replays/{id}/summary", s.withReplay(s.summary))
	mux.HandleFunc("GET /replays/{id}/frames", s.withReplay(s.frames))
	mux.HandleFunc("GET /replays/{id}/live", s.withReplay(s.live))
	mux.HandleFunc("DELETE /replays/{id}", s.remove)
	return s.auth(mux)
}

type server struct {
	m   *Manager
	cfg ServerConfig
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("replay api: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

func (s *server) auth(next http.Handler) http.Handler {
	if s.cfg.Token == "" {
		return next
	}
	want := []byte("Bearer " + s.cfg.Token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing or wrong bearer token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type capabilities struct {
	Generators   []string `json:"generators"`
	Rules        []string `json:"rules"`
	Scenarios    []string `json:"scenarios"`
	Attacks      []string `json:"attacks"`
	TieBreaks    []string `json:"tieBreaks"`
	MajorityWait []string `json:"majorityWait"`
	Replay       []string `json:"replay"` // replay kinds implemented: "sync" now, "attack" later
}

func buildInfo() (version, commit string) {
	version, commit = "dev", ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		if bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			version = bi.Main.Version
		}
		for _, kv := range bi.Settings {
			if kv.Key == "vcs.revision" {
				commit = kv.Value
			}
		}
	}
	return version, commit
}

func (s *server) health(w http.ResponseWriter, _ *http.Request) {
	version, commit := buildInfo()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"contract":  Contract,
		"version":   version,
		"gitCommit": commit,
		"worker":    s.cfg.Worker,
		"capabilities": capabilities{
			Generators:   tpm_rng.Names(),
			Rules:        tpm_learnRules.Names(),
			Scenarios:    tpm_stimHandlers.Names(),
			Attacks:      attacks.AttackNames(),
			TieBreaks:    attacks.TieBreakNames(),
			MajorityWait: []string{"FIXED"},
			Replay:       []string{"sync"},
		},
		"limits":  s.m.Limits(),
		"replays": map[string]int{"running": s.m.Running()},
	})
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	var spec Spec
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		writeError(w, http.StatusBadRequest, "bad_spec", err.Error())
		return
	}
	rp, err := s.m.Create(spec)
	switch {
	case errors.Is(err, ErrBusy):
		writeError(w, http.StatusTooManyRequests, "busy", err.Error())
		return
	case IsUnsupported(err):
		writeError(w, http.StatusUnprocessableEntity, "unsupported", err.Error())
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, "bad_spec", err.Error())
		return
	}
	log.Printf("replay %s: started %v (label %v)", rp.ID, spec.RNG, spec.Label)
	writeJSON(w, http.StatusCreated, rp.Status())
}

func (s *server) withReplay(h func(http.ResponseWriter, *http.Request, *Replay)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rp := s.m.Get(r.PathValue("id"))
		if rp == nil {
			writeError(w, http.StatusNotFound, "replay_gone", "no replay with that id (finished replays are evicted when memory is needed)")
			return
		}
		h(w, r, rp)
	}
}

func (s *server) status(w http.ResponseWriter, _ *http.Request, rp *Replay) {
	writeJSON(w, http.StatusOK, rp.Status())
}

// intParam reads a non-negative integer query parameter, def when absent.
func intParam(r *http.Request, name string, def int) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", name)
	}
	return n, nil
}

func (s *server) summary(w http.ResponseWriter, r *http.Request, rp *Replay) {
	from, err := intParam(r, "from", 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rp.Summary(from))
}

func (s *server) frames(w http.ResponseWriter, r *http.Request, rp *Replay) {
	from, err := intParam(r, "from", 0)
	if err == nil {
		var to int
		if to, err = intParam(r, "to", from+1); err == nil {
			if a := r.URL.Query().Get("attackers"); a != "" && strings.TrimSpace(a) != "" {
				writeError(w, http.StatusUnprocessableEntity, "unsupported", "sync replays have no attackers")
				return
			}
			writeJSON(w, http.StatusOK, rp.Frames(from, to))
			return
		}
	}
	writeError(w, http.StatusBadRequest, "bad_request", err.Error())
}

func (s *server) remove(w http.ResponseWriter, r *http.Request) {
	if !s.m.Delete(r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "replay_gone", "no replay with that id")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// live streams the summary as it grows (SSE): first everything so far, then new steps every LivePoll, a ping
// every PingEvery so proxies keep the stream open, and an `end` event with the result.
func (s *server) live(w http.ResponseWriter, r *http.Request, rp *Replay) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "no_streaming", "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func(event string, v any) bool {
		data, err := json.Marshal(v)
		if err != nil {
			log.Printf("replay %s: marshal %s: %v", rp.ID, event, err)
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	poll := time.NewTicker(s.cfg.LivePoll)
	defer poll.Stop()
	lastPing := time.Now()
	next := 0
	for {
		done := !rp.Running() // read before the rows, so the last rows are sent before `end`
		if sum := rp.Summary(next); len(sum.Matches) > 0 {
			if !send("steps", sum) {
				return
			}
			next = sum.From + len(sum.Matches)
			lastPing = time.Now()
		}
		if done {
			st := rp.Status()
			if st.State == StateFailed {
				send("failed", map[string]string{"error": st.Error})
			} else {
				send("end", st.Result)
			}
			return
		}
		if time.Since(lastPing) >= s.cfg.PingEvery {
			if !send("ping", map[string]int{"step": rp.Steps()}) {
				return
			}
			lastPing = time.Now()
		}
		select {
		case <-r.Context().Done():
			return
		case <-rp.Done():
		case <-poll.C:
		}
	}
}
