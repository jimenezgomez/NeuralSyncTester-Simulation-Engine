package tpm_rng

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// osEntropy draws from crypto/rand. It ignores seed and session: every run is different.
type osEntropy struct{}

func (osEntropy) Name() string { return "OS_ENTROPY" }
func (osEntropy) Seeded() bool { return false }
func (osEntropy) ValidateInputRange(m int) error {
	if m < 1 {
		return fmt.Errorf("input range M must be >= 1, got %d", m)
	}
	return nil
}
func (osEntropy) Session(uint64, int64) SessionRNG { return osEntropySession{} }

type osEntropySession struct{}

func (osEntropySession) InitialWeights(_ int, k, n []int, l int) [][][]int {
	w := make([][][]int, len(k))
	for layer := range k {
		w[layer] = make([][]int, k[layer])
		for j := range w[layer] {
			w[layer][j] = make([]int, n[layer])
			for i := range w[layer][j] {
				w[layer][j][i] = cryptoIntn(2*l+1) - l // uniform in [-l, l]
			}
		}
	}
	return w
}

func (osEntropySession) Stimulus(dst [][]int, _ int64, k, n, m int) [][]int {
	dst = reuse2D(dst, k, n)
	for j := range dst {
		for i := range dst[j] {
			dst[j][i] = (cryptoIntn(2)*2 - 1) * (cryptoIntn(m) + 1)
		}
	}
	return dst
}

func (osEntropySession) Intn(n int) int { return cryptoIntn(n) }

// cryptoIntn returns a uniform value in [0, n) from crypto/rand (0 if n <= 0).
func cryptoIntn(n int) int {
	if n <= 0 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return int(v.Int64())
}
