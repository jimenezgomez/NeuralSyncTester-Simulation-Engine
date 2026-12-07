// Package replaybench measures what a replay costs on the machine that runs it: CPU time per simulated step on one
// goroutine, and memory per full state (A, B and the attackers). The numbers size the replay service's memory budget
// and checkpoint interval (NeuralSyncTester docs/architecture.md). It has no code outside its benchmarks.
//
// Run from the repository root:
//
//	go test ./internal/engine/replaybench -run '^$' -bench . -benchtime 1x
package replaybench
