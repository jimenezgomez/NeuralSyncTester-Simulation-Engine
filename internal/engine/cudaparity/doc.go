// Package cudaparity holds the bit-exact parity tests between this engine and cuda-mtpm
// (../cuda-mtpm, a sibling submodule in NeuralSyncTester). Golden data comes from cuda-mtpm's mtpm/reference.py, which matches its
// CUDA kernels bit for bit; regenerate it with tools/cuda_parity/gen_golden.py.
package cudaparity
