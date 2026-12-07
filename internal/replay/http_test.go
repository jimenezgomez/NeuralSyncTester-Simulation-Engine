package replay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const token = "secret"

func newTestServer(t *testing.T, limits Limits) *httptest.Server {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h := NewHandler(NewManager(ctx, limits), ServerConfig{Token: token, Worker: "test-engine",
		LivePoll: 5 * time.Millisecond, PingEvery: time.Hour})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path string, body any, out any) int {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, srv.URL+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return res.StatusCode
}

func TestHTTPAuth(t *testing.T) {
	srv := newTestServer(t, DefaultLimits)
	for _, auth := range []string{"", "Bearer wrong", token} {
		req, _ := http.NewRequest("GET", srv.URL+"/health", nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("Authorization %q: status %d, want 401", auth, res.StatusCode)
		}
	}
}

func TestHTTPHealth(t *testing.T) {
	srv := newTestServer(t, DefaultLimits)
	var h struct {
		Status, Contract, Worker string
		Capabilities             map[string][]string
		Limits                   Limits
		Replays                  map[string]int
	}
	if code := call(t, srv, "GET", "/health", nil, &h); code != 200 {
		t.Fatalf("status %d", code)
	}
	if h.Status != "ok" || h.Contract != Contract || h.Worker != "test-engine" || h.Limits != DefaultLimits {
		t.Fatalf("health %+v", h)
	}
	for _, k := range []string{"generators", "rules", "scenarios", "attacks", "tieBreaks"} {
		if len(h.Capabilities[k]) == 0 {
			t.Errorf("capability %s empty", k)
		}
	}
	if _, ok := h.Replays["running"]; !ok {
		t.Error("replays.running missing")
	}
}

func TestHTTPReplayLifecycle(t *testing.T) {
	srv := newTestServer(t, DefaultLimits)
	s := spec([]int{4, 2}, []int{8, 3}, 3, "HEBBIAN", "PARTIAL_OVERLAP", "PHILOX", 5, 3, 20000)
	var st Status
	if code := call(t, srv, "POST", "/replays", s, &st); code != http.StatusCreated {
		t.Fatalf("create: %d", code)
	}
	if st.ID == "" || st.Spec.RNG.Seed != "5" {
		t.Fatalf("create returned %+v", st)
	}

	// SSE: everything so far, then the rest, then `end` with the result.
	req, _ := http.NewRequest("GET", srv.URL+"/replays/"+st.ID+"/live", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("live content type %q", ct)
	}
	rows, next := 0, 0
	var end *Result
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	event := ""
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data := []byte(strings.TrimPrefix(line, "data: "))
			switch event {
			case "steps":
				var sum Summary
				if err := json.Unmarshal(data, &sum); err != nil {
					t.Fatal(err)
				}
				if sum.From != next {
					t.Fatalf("steps event from %d, expected %d", sum.From, next)
				}
				next += len(sum.Matches)
				rows += len(sum.Matches)
			case "end":
				end = &Result{}
				if err := json.Unmarshal(data, end); err != nil {
					t.Fatal(err)
				}
			default:
				t.Fatalf("unexpected event %q", event)
			}
		}
	}
	res.Body.Close()
	if end == nil {
		t.Fatal("stream closed without an end event")
	}
	if rows != end.Steps+1 {
		t.Fatalf("live sent %d rows for %d steps", rows, end.Steps)
	}

	if code := call(t, srv, "GET", "/replays/"+st.ID, nil, &st); code != 200 || st.State != StateDone ||
		st.Result.Steps != end.Steps || st.EndedAt == nil {
		t.Fatalf("status %d %+v", code, st)
	}
	var sum Summary
	if code := call(t, srv, "GET", "/replays/"+st.ID+"/summary?from=10", nil, &sum); code != 200 ||
		sum.From != 10 || len(sum.Matches) != end.Steps-9 || sum.TotalWeights != 4*8+2*3 {
		t.Fatalf("summary %d from %d rows %d total %d", code, sum.From, len(sum.Matches), sum.TotalWeights)
	}
	// Raw JSON: every per-step column is an array of numbers (a plain []uint8 would come out as base64).
	var raw map[string]json.RawMessage
	if code := call(t, srv, "GET", "/replays/"+st.ID+"/summary?from=0", nil, &raw); code != 200 {
		t.Fatalf("summary: %d", code)
	}
	for _, k := range []string{"matches", "overlap", "tauA", "tauB", "learned"} {
		var nums []float64
		if err := json.Unmarshal(raw[k], &nums); err != nil || len(nums) != end.Steps+1 {
			t.Errorf("summary %s is not an array of %d numbers: %.40s (%v)", k, end.Steps+1, raw[k], err)
		}
	}
	var frames []Frame
	if code := call(t, srv, "GET", "/replays/"+st.ID+"/frames?from=0&to=3", nil, &frames); code != 200 ||
		len(frames) != 3 || frames[0].Detail != nil || frames[2].Detail == nil || len(frames[2].Detail.InputsA) != 2 {
		t.Fatalf("frames %d %+v", code, frames)
	}
	if code := call(t, srv, "GET", "/replays/"+st.ID+"/frames?from=x", nil, nil); code != 400 {
		t.Errorf("bad from: %d", code)
	}
	if code := call(t, srv, "DELETE", "/replays/"+st.ID, nil, nil); code != http.StatusNoContent {
		t.Fatalf("delete: %d", code)
	}
	var e map[string]string
	if code := call(t, srv, "GET", "/replays/"+st.ID, nil, &e); code != 404 || e["error"] != "replay_gone" {
		t.Fatalf("after delete: %d %v", code, e)
	}
}

func TestHTTPCreateErrors(t *testing.T) {
	limits := DefaultLimits
	limits.MaxReplays = 1
	srv := newTestServer(t, limits)
	ok := spec([]int{3}, []int{10}, 3, "HEBBIAN", "NO_OVERLAP", "PHILOX", 7, 0, 1000)
	attack := ok
	attack.Attack = &AttackSpec{Type: "GEOMETRIC", Attackers: 100, SuccessOverlap: 0.98}
	badSeed := ok
	badSeed.RNG.Seed = "x"
	var e map[string]string
	if code := call(t, srv, "POST", "/replays", attack, &e); code != 422 || e["error"] != "unsupported" {
		t.Errorf("attack: %d %v", code, e)
	}
	if code := call(t, srv, "POST", "/replays", badSeed, &e); code != 400 {
		t.Errorf("bad seed: %d %v", code, e)
	}
	if code := call(t, srv, "POST", "/replays", map[string]any{"network": 1}, &e); code != 400 {
		t.Errorf("malformed json: %d", code)
	}
	if code := call(t, srv, "POST", "/replays", map[string]any{"nope": 1}, &e); code != 400 {
		t.Errorf("unknown field: %d", code)
	}
	if code := call(t, srv, "POST", "/replays", slow(), nil); code != http.StatusCreated {
		t.Fatalf("slow replay: %d", code)
	}
	if code := call(t, srv, "POST", "/replays", ok, &e); code != 429 || e["error"] != "busy" {
		t.Errorf("busy: %d %v", code, e)
	}
}
