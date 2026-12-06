package tpm_rng

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"testing"
)

// Golden data from cuda-mtpm's mtpm/reference.py (bit-exact with its kernels);
// regenerate with tools/cuda_parity/gen_golden.py.
type rngGolden struct {
	Cases []struct {
		RNG     string               `json:"rng"`
		Seed    uint64               `json:"seed"`
		Session int64                `json:"session"`
		K       []int                `json:"K"`
		N       []int                `json:"N"`
		L       int                  `json:"L"`
		Weights map[string][][][]int `json:"weights"` // machine id -> per layer [K][N]
		Inputs  map[string][][]int   `json:"inputs"`  // step -> [K0][N0]
	} `json:"cases"`
}

func TestCounterGeneratorsMatchCudaMtpm(t *testing.T) {
	data, err := os.ReadFile("testdata/cuda_mtpm_rng.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden rngGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Cases) == 0 {
		t.Fatal("no golden cases")
	}
	for _, c := range golden.Cases {
		gen, err := Get(c.RNG)
		if err != nil {
			t.Fatal(err)
		}
		rng := gen.Session(c.Seed, c.Session)
		for machine, want := range c.Weights {
			m, _ := strconv.Atoi(machine)
			if got := rng.InitialWeights(m, c.K, c.N, c.L); !reflect.DeepEqual(got, want) {
				t.Errorf("%s session %d machine %d: weights differ from cuda-mtpm", c.RNG, c.Session, m)
			}
		}
		var buf [][]int
		for step, want := range c.Inputs {
			s, _ := strconv.ParseInt(step, 10, 64)
			if buf = rng.Stimulus(buf, s, c.K[0], c.N[0], 1); !reflect.DeepEqual(buf, want) {
				t.Errorf("%s session %d step %d: inputs differ from cuda-mtpm", c.RNG, c.Session, s)
			}
		}
	}
}

func TestCounterGeneratorsAreDeterministic(t *testing.T) {
	k, n := []int{6, 3}, []int{30, 6}
	for _, name := range []string{"PHILOX", "SPLITMIX"} {
		gen, _ := Get(name)
		a, b := gen.Session(42, 3), gen.Session(42, 3)
		// Different call order must not matter for weights and inputs.
		b.Stimulus(nil, 5, 6, 30, 1)
		if !reflect.DeepEqual(a.InitialWeights(2, k, n, 3), b.InitialWeights(2, k, n, 3)) {
			t.Errorf("%s: same (seed, session, machine) gave different weights", name)
		}
		if !reflect.DeepEqual(a.Stimulus(nil, 9, 6, 30, 1), b.Stimulus(nil, 9, 6, 30, 1)) {
			t.Errorf("%s: same (seed, session, step) gave different inputs", name)
		}
		if reflect.DeepEqual(a.InitialWeights(0, k, n, 3), a.InitialWeights(1, k, n, 3)) {
			t.Errorf("%s: machines 0 and 1 got the same weights", name)
		}
		c, d := gen.Session(42, 3), gen.Session(42, 3)
		for i := 0; i < 50; i++ {
			if x, y := c.Intn(7), d.Intn(7); x != y || x < 0 || x >= 7 {
				t.Fatalf("%s: Intn not deterministic or out of range: %d %d", name, x, y)
			}
		}
	}
}

func TestOSEntropyRanges(t *testing.T) {
	gen, _ := Get("os-entropy")
	if gen.Seeded() {
		t.Error("OS_ENTROPY must not report itself as seeded")
	}
	rng := gen.Session(0, 0)
	for _, layer := range rng.InitialWeights(0, []int{4}, []int{50}, 3) {
		for _, row := range layer {
			for _, v := range row {
				if v < -3 || v > 3 {
					t.Fatalf("weight %d outside [-3, 3]", v)
				}
			}
		}
	}
	for _, row := range rng.Stimulus(nil, 0, 4, 50, 3) {
		for _, v := range row {
			if v == 0 || v < -3 || v > 3 {
				t.Fatalf("input %d outside ±{1..3}", v)
			}
		}
	}
}

func TestRegistry(t *testing.T) {
	for _, name := range []string{"PHILOX", "philox", "SPLITMIX", "OS_ENTROPY", "os-entropy", "CRYPTO"} {
		if _, err := Get(name); err != nil {
			t.Errorf("Get(%q): %v", name, err)
		}
	}
	if _, err := Get("MERSENNE"); err == nil {
		t.Error("unknown generator must fail")
	}
	for _, name := range []string{"PHILOX", "SPLITMIX"} {
		gen, _ := Get(name)
		if gen.ValidateInputRange(1) != nil || gen.ValidateInputRange(2) == nil {
			t.Errorf("%s must accept M = 1 only", name)
		}
	}
}

func TestStimulusReusesBuffer(t *testing.T) {
	gen, _ := Get("PHILOX")
	rng := gen.Session(1, 0)
	buf := rng.Stimulus(nil, 0, 4, 10, 1)
	first := &buf[0][0]
	buf = rng.Stimulus(buf, 1, 4, 10, 1)
	if &buf[0][0] != first {
		t.Error("Stimulus reallocated a buffer that was large enough")
	}
}
