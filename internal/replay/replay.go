package replay

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/internal/engine"
	"github.com/jimenezgomez/NeuralSyncTester-Simulation-Engine/pkg/tpm/tpm_rng"
)

// Replay states.
const (
	StateRunning = "running"
	StateDone    = "done"
	StateFailed  = "failed"
)

// Bytes kept per step by the summary: matches uint32, overlap float32, tauA, tauB, learned.
const summaryBytesPerStep = 4 + 4 + 1 + 1 + 1

// estimateBytes is the memory a replay of maxSteps steps can reach: the summary plus int8 checkpoints of A and B.
func estimateBytes(maxSteps, every, total int) int64 {
	rows := int64(maxSteps) + 1
	checkpoints := int64(maxSteps/every) + 1
	return rows*summaryBytesPerStep + checkpoints*2*int64(total)
}

// Result is how the session ended, comparable with cuda-mtpm's sessions row.
type Result struct {
	Status           string    `json:"status"` // ON_SYNC or LIMIT_REACHED (sync replays)
	Steps            int       `json:"steps"`
	LearnSteps       int       `json:"learnSteps"`
	AttackerOverlaps []float64 `json:"attackerOverlaps"`
}

// Status is a replay's public state (GET /replays/{id}).
type Status struct {
	ID        string     `json:"id"`
	State     string     `json:"state"`
	Step      int        `json:"step"`
	Spec      Spec       `json:"spec"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
	Result    *Result    `json:"result,omitempty"`
	Error     string     `json:"error,omitempty"`
}

// Summary is the per-step table, index = step 0..Steps (entry 0 is the initial state; its tau/learned are 0).
type Summary struct {
	From         int       `json:"from"`
	Steps        int       `json:"steps"`
	TotalWeights int       `json:"totalWeights"`
	Matches      []uint32  `json:"matches"`
	Overlap      []float32 `json:"overlap"`
	TauA         []int8    `json:"tauA"`
	TauB         []int8    `json:"tauB"`
	Learned      Flags     `json:"learned"`
}

// Flags are 0/1 per step. A named type so JSON writes an array of numbers: encoding/json turns a plain []uint8
// into a base64 string.
type Flags []uint8

// MarshalJSON writes the flags as [0,1,...].
func (f Flags) MarshalJSON() ([]byte, error) {
	out := make([]byte, 0, 2*len(f)+2)
	out = append(out, '[')
	for i, v := range f {
		if i > 0 {
			out = append(out, ',')
		}
		out = strconv.AppendUint(out, uint64(v), 10)
	}
	return append(out, ']'), nil
}

// UnmarshalJSON reads [0,1,...].
func (f *Flags) UnmarshalJSON(data []byte) error {
	var v []uint8Number
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*f = make(Flags, len(v))
	for i, x := range v {
		(*f)[i] = uint8(x)
	}
	return nil
}

// uint8Number decodes one JSON number into a uint8 (a []uint8 target would expect base64).
type uint8Number uint8

// Frame is everything needed to draw one step (shape of the viewer's StepFrame).
type Frame struct {
	Step     int         `json:"step"`
	WeightsA [][][]int   `json:"weightsA"`
	WeightsB [][][]int   `json:"weightsB"`
	Detail   *StepDetail `json:"detail,omitempty"`
}

// StepDetail is the step that produced a frame; absent at step 0.
type StepDetail struct {
	InputsA [][][]int `json:"inputsA"`
	InputsB [][][]int `json:"inputsB"`
	SigmasA [][]int   `json:"sigmasA"`
	SigmasB [][]int   `json:"sigmasB"`
	TauA    int       `json:"tauA"`
	TauB    int       `json:"tauB"`
	Learned bool      `json:"learned"`
}

// Replay is one session being (or already) re-simulated.
type Replay struct {
	ID    string
	spec  Spec
	r     resolved
	every int // checkpoint interval in steps

	mu          sync.RWMutex
	matches     []uint32
	overlap     []float32
	tauA, tauB  []int8
	learned     []uint8
	checkpoints [][]int8 // checkpoint i: weights of A then B after step i*every, flattened
	state       string
	result      *Result
	err         string
	startedAt   time.Time
	endedAt     time.Time
	lastUsed    atomic.Int64 // unix nanoseconds of the last read, for LRU eviction

	cancel context.CancelFunc
	done   chan struct{}
}

func newReplay(id string, spec Spec, r resolved, every int) *Replay {
	rp := &Replay{ID: id, spec: spec, r: r, every: every, state: StateRunning, startedAt: time.Now(),
		done: make(chan struct{})}
	rp.touch()
	return rp
}

// start simulates in a new goroutine until the session syncs, reaches maxSteps or ctx is cancelled.
func (rp *Replay) start(ctx context.Context) {
	ctx, rp.cancel = context.WithCancel(ctx)
	go func() {
		defer close(rp.done)
		defer func() {
			if p := recover(); p != nil {
				rp.fail(fmt.Sprintf("simulation panicked: %v", p))
			}
		}()
		rp.run(ctx)
	}()
}

// Done is closed when the simulation stops.
func (rp *Replay) Done() <-chan struct{} { return rp.done }

// Stop cancels the simulation (no-op once it ended).
func (rp *Replay) Stop() {
	if rp.cancel != nil {
		rp.cancel()
	}
}

// run mirrors sync.SimulateTrackedSync step for step (same RNG calls, same learning condition, same stop rule), so
// the replay ends exactly as the batch engine and cuda-mtpm did; on top it records the summary and checkpoints.
func (rp *Replay) run(ctx context.Context) {
	s := rp.r.settings
	rng := rp.r.source.RNG()
	a := engine.NewMTPMStateFrom(s, rng, tpm_rng.MachineA)
	b := engine.NewMTPMStateFrom(s, rng, tpm_rng.MachineB)

	m := rp.record(&a, &b, 0, 0, false)
	rp.checkpoint(&a, &b)
	steps, learnSteps := 0, 0
	var input [][]int
	for m != rp.r.total && steps < rp.spec.MaxSteps {
		if steps&1023 == 0 && ctx.Err() != nil {
			rp.fail("cancelled")
			return
		}
		input = rng.Stimulus(input, int64(steps), s.K[0], s.N[0], s.M)
		a.Stimulate(s, input)
		b.Stimulate(s, input)
		steps++
		tauA, tauB := a.NetworkOutput, b.NetworkOutput
		learned := tauA == tauB
		if learned {
			a.Learn(s, tauB)
			b.Learn(s, tauA)
			learnSteps++
		}
		m = rp.record(&a, &b, tauA, tauB, learned)
		if steps%rp.every == 0 {
			rp.checkpoint(&a, &b)
		}
	}
	status := "LIMIT_REACHED"
	if m == rp.r.total {
		status = "ON_SYNC"
	}
	rp.mu.Lock()
	rp.state = StateDone
	rp.result = &Result{Status: status, Steps: steps, LearnSteps: learnSteps, AttackerOverlaps: []float64{}}
	rp.endedAt = time.Now()
	rp.mu.Unlock()
}

func (rp *Replay) touch() { rp.lastUsed.Store(time.Now().UnixNano()) }

func (rp *Replay) fail(msg string) {
	rp.mu.Lock()
	defer rp.mu.Unlock()
	rp.state = StateFailed
	rp.err = msg
	rp.endedAt = time.Now()
}

// compare returns how many weights A and B share and their cosine overlap.
func compare(a, b [][][]int) (matches int, overlap float32) {
	var dot, na, nb int64
	for l := range a {
		for j := range a[l] {
			wa, wb := a[l][j], b[l][j]
			for i, x := range wa {
				y := wb[i]
				if x == y {
					matches++
				}
				dot += int64(x * y)
				na += int64(x * x)
				nb += int64(y * y)
			}
		}
	}
	if na > 0 && nb > 0 {
		overlap = float32(float64(dot) / math.Sqrt(float64(na)*float64(nb)))
	}
	return matches, overlap
}

func (rp *Replay) record(a, b *engine.MTPMState, tauA, tauB int, learned bool) int {
	m, ov := compare(a.Weights, b.Weights)
	var l uint8
	if learned {
		l = 1
	}
	rp.mu.Lock()
	rp.matches = append(rp.matches, uint32(m))
	rp.overlap = append(rp.overlap, ov)
	rp.tauA = append(rp.tauA, int8(tauA))
	rp.tauB = append(rp.tauB, int8(tauB))
	rp.learned = append(rp.learned, l)
	rp.mu.Unlock()
	return m
}

func (rp *Replay) checkpoint(a, b *engine.MTPMState) {
	cp := make([]int8, 0, 2*rp.r.total)
	for _, w := range [][][][]int{a.Weights, b.Weights} {
		for l := range w {
			for j := range w[l] {
				for _, x := range w[l][j] {
					cp = append(cp, int8(x))
				}
			}
		}
	}
	rp.mu.Lock()
	rp.checkpoints = append(rp.checkpoints, cp)
	rp.mu.Unlock()
}

// restore rebuilds the states of A and B from checkpoint cp.
func (rp *Replay) restore(cp []int8) (engine.MTPMState, engine.MTPMState) {
	s := rp.r.settings
	pos := 0
	machine := func() engine.MTPMState {
		w := make([][][]int, s.H)
		for l := range w {
			w[l] = make([][]int, s.K[l])
			for j := range w[l] {
				w[l][j] = make([]int, s.N[l])
				for i := range w[l][j] {
					w[l][j][i] = int(cp[pos])
					pos++
				}
			}
		}
		return engine.MTPMState{Weights: w, InputBuffer: make([][][]int, s.H), OutputBuffer: make([][]int, s.H)}
	}
	a := machine()
	b := machine()
	return a, b
}

// Status returns the replay's public state.
func (rp *Replay) Status() Status {
	rp.mu.RLock()
	defer rp.mu.RUnlock()
	st := Status{ID: rp.ID, State: rp.state, Step: len(rp.matches) - 1, Spec: rp.spec, StartedAt: rp.startedAt,
		Result: rp.result, Error: rp.err}
	if st.Step < 0 {
		st.Step = 0
	}
	if !rp.endedAt.IsZero() {
		t := rp.endedAt
		st.EndedAt = &t
	}
	return st
}

// Running reports whether the simulation is still going.
func (rp *Replay) Running() bool {
	rp.mu.RLock()
	defer rp.mu.RUnlock()
	return rp.state == StateRunning
}

// Steps is the number of steps simulated so far.
func (rp *Replay) Steps() int {
	rp.mu.RLock()
	defer rp.mu.RUnlock()
	return len(rp.matches) - 1
}

// Summary returns the summary rows from step `from` on (copies, safe to use while the replay runs).
func (rp *Replay) Summary(from int) Summary {
	rp.touch()
	rp.mu.RLock()
	defer rp.mu.RUnlock()
	n := len(rp.matches)
	from = min(max(from, 0), n)
	return Summary{
		From:         from,
		Steps:        n - 1,
		TotalWeights: rp.r.total,
		Matches:      append([]uint32{}, rp.matches[from:]...),
		Overlap:      append([]float32{}, rp.overlap[from:]...),
		TauA:         append([]int8{}, rp.tauA[from:]...),
		TauB:         append([]int8{}, rp.tauB[from:]...),
		Learned:      append(Flags{}, rp.learned[from:]...),
	}
}

// MaxFrames is the most frames one call returns.
const MaxFrames = 256

// Frames recomputes steps [from, to) from the nearest checkpoint, clamped to the steps simulated so far and to
// MaxFrames. Frame s holds the weights after step s and the inputs/sigmas of step s.
func (rp *Replay) Frames(from, to int) []Frame {
	rp.mu.RLock()
	last := len(rp.matches) - 1
	from = max(from, 0)
	to = min(to, last+1, from+MaxFrames)
	if from >= to {
		rp.mu.RUnlock()
		return []Frame{}
	}
	// Frame `from` needs the step that produced it, so start from the checkpoint before it (step 0 has no detail).
	base := 0
	if from > 0 {
		base = (from - 1) / rp.every * rp.every
	}
	cp := rp.checkpoints[base/rp.every]
	rp.mu.RUnlock()
	rp.touch()

	s := rp.r.settings
	a, b := rp.restore(cp)
	rng := rp.r.source.RNG()
	frames := make([]Frame, 0, to-from)
	if from == 0 {
		frames = append(frames, Frame{Step: 0, WeightsA: copy3(a.Weights), WeightsB: copy3(b.Weights)})
	}
	var input [][]int
	for step := base + 1; step < to; step++ {
		input = rng.Stimulus(input, int64(step-1), s.K[0], s.N[0], s.M)
		a.Stimulate(s, input)
		b.Stimulate(s, input)
		tauA, tauB := a.NetworkOutput, b.NetworkOutput
		learned := tauA == tauB
		var detail *StepDetail
		if step >= from { // inputs and sigmas before learning changes nothing in them, but copy before buffers are reused
			detail = &StepDetail{InputsA: copy3(a.InputBuffer), InputsB: copy3(b.InputBuffer),
				SigmasA: copy2(a.OutputBuffer), SigmasB: copy2(b.OutputBuffer), TauA: tauA, TauB: tauB, Learned: learned}
		}
		if learned {
			a.Learn(s, tauB)
			b.Learn(s, tauA)
		}
		if detail != nil {
			frames = append(frames, Frame{Step: step, WeightsA: copy3(a.Weights), WeightsB: copy3(b.Weights), Detail: detail})
		}
	}
	return frames
}

// memory is the bytes this replay holds now.
func (rp *Replay) memory() int64 {
	rp.mu.RLock()
	defer rp.mu.RUnlock()
	return int64(len(rp.matches))*summaryBytesPerStep + int64(len(rp.checkpoints))*2*int64(rp.r.total)
}

func copy2(src [][]int) [][]int {
	out := make([][]int, len(src))
	for i := range src {
		out[i] = append([]int{}, src[i]...)
	}
	return out
}

func copy3(src [][][]int) [][][]int {
	out := make([][][]int, len(src))
	for i := range src {
		out[i] = copy2(src[i])
	}
	return out
}
