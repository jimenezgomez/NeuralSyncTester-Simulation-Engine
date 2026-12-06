package tpm_rng

// Philox4x32-10 (Salmon et al., SC'11; Random123 / cuRAND constants), laid out exactly as cuda-mtpm
// (mtpm/csrc/common.cuh, philox_block): key = seed, counter = (index, major, session_lo,
// stream ^ (session_hi << 1)), where major is the step (inputs) or the machine id (weights).

const (
	philoxM0 uint32 = 0xD2511F53
	philoxM1 uint32 = 0xCD9E8D57
	philoxW0 uint32 = 0x9E3779B9
	philoxW1 uint32 = 0xBB67AE85

	streamInput  uint32 = 0 // cuda-mtpm STREAM_INPUT
	streamWeight uint32 = 1 // cuda-mtpm STREAM_WEIGHT
	streamAux    uint32 = 2 // Go only: auxiliary draws (Intn); no cuda-mtpm counterpart yet
)

// Philox4x32_10 applies 10 Philox rounds to counter c under key k.
func Philox4x32_10(c [4]uint32, k [2]uint32) [4]uint32 {
	for r := 0; r < 10; r++ {
		if r > 0 {
			k[0] += philoxW0
			k[1] += philoxW1
		}
		p0 := uint64(philoxM0) * uint64(c[0])
		p1 := uint64(philoxM1) * uint64(c[2])
		c = [4]uint32{uint32(p1>>32) ^ c[1] ^ k[0], uint32(p1), uint32(p0>>32) ^ c[3] ^ k[1], uint32(p0)}
	}
	return c
}

type philox struct{}

func (philox) Name() string                   { return "PHILOX" }
func (philox) Seeded() bool                   { return true }
func (philox) ValidateInputRange(m int) error { return validateBinaryInputs("PHILOX", m) }
func (philox) Session(seed uint64, session int64) SessionRNG {
	return &philoxSession{
		key:       [2]uint32{uint32(seed), uint32(seed >> 32)},
		sessionLo: uint32(uint64(session)),
		sessionHi: uint32(uint64(session) >> 32),
	}
}

type philoxSession struct {
	key                  [2]uint32
	sessionLo, sessionHi uint32
	auxCounter           uint64
}

// block returns the 4 words of block `index` for (stream, major) of this session.
func (s *philoxSession) block(stream uint32, major, index uint64) [4]uint32 {
	return Philox4x32_10([4]uint32{uint32(index), uint32(major), s.sessionLo, stream ^ (s.sessionHi << 1)}, s.key)
}

func (s *philoxSession) InitialWeights(machine int, k, n []int, l int) [][][]int {
	var cached [4]uint32
	cachedBlock := -1
	return counterWeights(k, n, l, func(pos int) uint32 {
		if b := pos >> 2; b != cachedBlock {
			cached, cachedBlock = s.block(streamWeight, uint64(machine), uint64(b)), b
		}
		return cached[pos&3]
	})
}

func (s *philoxSession) Stimulus(dst [][]int, step int64, k, n, _ int) [][]int {
	var cached [4]uint32
	cachedBlock := -1
	return bitsStimulus(dst, k, n, func(w int) uint32 {
		if b := w >> 2; b != cachedBlock {
			cached, cachedBlock = s.block(streamInput, uint64(step), uint64(b)), b
		}
		return cached[w&3]
	})
}

func (s *philoxSession) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	c := s.auxCounter
	s.auxCounter++
	// major = high half of the counter, index = low half: 2^64 draws per session.
	return intnFromU32(s.block(streamAux, c>>32, c&0xFFFFFFFF)[0], n)
}
