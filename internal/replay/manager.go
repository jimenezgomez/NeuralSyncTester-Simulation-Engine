package replay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
)

// Limits bound what the engine accepts; they are reported by GET /health.
type Limits struct {
	MaxReplays      int `json:"maxReplays"`      // replays simulating at the same time
	MemoryBudgetMiB int `json:"memoryBudgetMib"` // summaries + checkpoints of every kept replay
	CheckpointEvery int `json:"checkpointEvery"` // steps between weight checkpoints
	MaxSteps        int `json:"maxSteps"`        // largest maxSteps a spec may ask for
}

// DefaultLimits come from the benchmark on the engine PC (NeuralSyncTester docs/architecture.md, "Replay").
var DefaultLimits = Limits{MaxReplays: 2, MemoryBudgetMiB: 2048, CheckpointEvery: 1000, MaxSteps: 1_000_000}

func (l Limits) budgetBytes() int64 { return int64(l.MemoryBudgetMiB) << 20 }

// ErrBusy means MaxReplays replays are already simulating.
var ErrBusy = errors.New("busy: the engine is already running its maximum of replays")

// Manager owns the replays: it starts them, finds them by id and evicts finished ones (least recently read first)
// when the memory budget needs room. It is safe for concurrent use.
type Manager struct {
	limits  Limits
	ctx     context.Context
	mu      sync.Mutex
	replays map[string]*Replay
}

// NewManager returns a manager whose replays stop when ctx is cancelled.
func NewManager(ctx context.Context, limits Limits) *Manager {
	return &Manager{limits: limits, ctx: ctx, replays: map[string]*Replay{}}
}

// Limits returns the manager's limits.
func (m *Manager) Limits() Limits { return m.limits }

// Create validates spec and starts its replay. Errors: *SpecError (refused spec) or ErrBusy.
func (m *Manager) Create(spec Spec) (*Replay, error) {
	r, err := resolve(spec, m.limits)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runningLocked() >= m.limits.MaxReplays {
		return nil, ErrBusy
	}
	need := estimateBytes(spec.MaxSteps, m.limits.CheckpointEvery, r.total)
	if !m.makeRoomLocked(need) {
		return nil, ErrBusy // the running replays alone fill the budget
	}
	rp := newReplay(newID(), spec, r, m.limits.CheckpointEvery)
	m.replays[rp.ID] = rp
	rp.start(m.ctx)
	return rp, nil
}

// Get returns the replay with that id, or nil.
func (m *Manager) Get(id string) *Replay {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.replays[id]
}

// Delete stops and forgets a replay; false if there was none.
func (m *Manager) Delete(id string) bool {
	m.mu.Lock()
	rp := m.replays[id]
	delete(m.replays, id)
	m.mu.Unlock()
	if rp != nil {
		rp.Stop()
	}
	return rp != nil
}

// Running counts the replays still simulating.
func (m *Manager) Running() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.runningLocked()
}

func (m *Manager) runningLocked() int {
	n := 0
	for _, rp := range m.replays {
		if rp.Running() {
			n++
		}
	}
	return n
}

// makeRoomLocked evicts finished replays, least recently read first, until `need` more bytes fit in the budget.
// Running replays are charged at their full estimate, since they keep growing.
func (m *Manager) makeRoomLocked(need int64) bool {
	var used int64
	var finished []*Replay
	for _, rp := range m.replays {
		if rp.Running() {
			used += estimateBytes(rp.spec.MaxSteps, rp.every, rp.r.total)
		} else {
			used += rp.memory()
			finished = append(finished, rp)
		}
	}
	sort.Slice(finished, func(i, j int) bool { return finished[i].lastUsed.Load() < finished[j].lastUsed.Load() })
	for _, rp := range finished {
		if used+need <= m.limits.budgetBytes() {
			break
		}
		used -= rp.memory()
		delete(m.replays, rp.ID)
	}
	return used+need <= m.limits.budgetBytes()
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
