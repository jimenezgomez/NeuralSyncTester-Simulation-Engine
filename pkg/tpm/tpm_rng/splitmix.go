package tpm_rng

// SplitMix64 (Steele, Lea, Flood 2014) evaluated at a counter offset from a per-session key, exactly as
// cuda-mtpm (mtpm/csrc/common.cuh: make_session_rng, generate_inputs, init_machines).

const (
	splitGolden     uint64 = 0x9E3779B97F4A7C15
	splitSessionMul uint64 = 0xD1B54A32D192ED03
	splitInitSalt   uint64 = 0xA5A5A5A55A5A5A5A
	splitAuxSalt    uint64 = 0x5A5A5A5AA5A5A5A5 // Go only: auxiliary draws (Intn)
)

// Mix64 is the SplitMix64 finalizer (a bijective 64-bit hash).
func Mix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

type splitMix struct{}

func (splitMix) Name() string                   { return "SPLITMIX" }
func (splitMix) Seeded() bool                   { return true }
func (splitMix) ValidateInputRange(m int) error { return validateBinaryInputs("SPLITMIX", m) }
func (splitMix) Session(seed uint64, session int64) SessionRNG {
	return &splitMixSession{key: Mix64(seed ^ (uint64(session) * splitSessionMul))}
}

type splitMixSession struct {
	key        uint64
	auxCounter uint64
}

func (s *splitMixSession) InitialWeights(machine int, k, n []int, l int) [][][]int {
	size := 0
	for layer := range k {
		size += k[layer] * n[layer]
	}
	base := uint64(machine) * uint64(size)
	return counterWeights(k, n, l, func(pos int) uint32 {
		return uint32(Mix64((s.key ^ splitInitSalt) + (base+uint64(pos))*splitGolden))
	})
}

func (s *splitMixSession) Stimulus(dst [][]int, step int64, k, n, _ int) [][]int {
	words := uint64(k*n+31) / 32
	return bitsStimulus(dst, k, n, func(w int) uint32 {
		return uint32(Mix64(s.key + (uint64(step)*words+uint64(w))*splitGolden))
	})
}

func (s *splitMixSession) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	c := s.auxCounter
	s.auxCounter++
	return intnFromU32(uint32(Mix64((s.key^splitAuxSalt)+c*splitGolden)), n)
}
