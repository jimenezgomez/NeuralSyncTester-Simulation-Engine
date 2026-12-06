"""Generate golden data from cuda-mtpm's PyTorch reference (mtpm/reference.py) for the Go parity tests.

The reference reproduces the CUDA kernels bit for bit, so matching it means matching cuda-mtpm.

Usage (from this repo's root, with cuda-mtpm's conda env):

    ~/.conda/envs/mtpm/bin/python -I tools/cuda_parity/gen_golden.py --cuda-mtpm ~/Documents/TPM/cuda-mtpm

Writes:
    pkg/tpm/tpm_rng/testdata/cuda_mtpm_rng.json         initial weights and inputs per generator
    internal/engine/cudaparity/testdata/sessions.json   sync and attack results per session
"""
import argparse
import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--cuda-mtpm", required=True, type=Path, help="path to the cuda-mtpm checkout")
    args = ap.parse_args()
    sys.path.insert(0, str(args.cuda_mtpm.resolve()))

    import torch
    from mtpm.config import Attack, AttackConfig, Rng, Rule, TPMConfig
    from mtpm.reference import _SessionRng, _init_weights, _inputs, simulate_reference

    commit = subprocess.run(["git", "-C", str(args.cuda_mtpm), "rev-parse", "HEAD"], capture_output=True,
                            text=True).stdout.strip()
    source = {"cuda_mtpm_commit": commit, "generator": "tools/cuda_parity/gen_golden.py"}

    scenario = {0: "NO_OVERLAP", 1: "PARTIAL_OVERLAP", 2: "FULL_OVERLAP"}
    rule = {Rule.HEBBIAN: "HEBBIAN", Rule.ANTI_HEBBIAN: "ANTI-HEBBIAN", Rule.RANDOM_WALK: "RANDOM-WALK"}

    def net(cfg):
        return {"K": list(cfg.K), "N": list(cfg.N), "L": cfg.L, "rule": rule[cfg.rule],
                "scenario": scenario[int(cfg.overlap)]}

    # ---- RNG vectors: weights of machines 0..3 and inputs of a few steps, per generator and session.
    # K0*N0 = 180 inputs (6 words, 2 Philox blocks); S = 198 weights (50 Philox blocks).
    cfg = TPMConfig.full(K=(6, 3), N1=30, L=3)
    seed = 0x0000_0B0B_CAFE_1234  # both 32-bit key halves non-zero
    sessions, machines, steps = 3, [0, 1, 2, 3], [0, 1, 2, 31, 32, 1000]
    rng_cases = []
    for kind in (Rng.PHILOX, Rng.SPLITMIX):
        srng = _SessionRng(kind, seed, sessions, "cpu")
        W = _init_weights(cfg, srng, torch.tensor(machines), "cpu")  # per layer [B, m, K, N]
        for s in range(sessions):
            rng_cases.append({
                "rng": kind.name, "seed": seed, "session": s, **net(cfg),
                "weights": {str(m): [W[l][s, i].tolist() for l in range(cfg.H)] for i, m in enumerate(machines)},
                "inputs": {str(t): _inputs(cfg, srng, t)[s].tolist() for t in steps},
            })
    write(ROOT / "pkg/tpm/tpm_rng/testdata/cuda_mtpm_rng.json", {"source": source, "cases": rng_cases})

    # ---- Full sessions: pass 1 (sync) and pass 2 (attacks) of the reference.
    nets = [
        TPMConfig.single(K=3, N=10, L=3, rule=Rule.HEBBIAN),
        TPMConfig.single(K=3, N=16, L=2, rule=Rule.RANDOM_WALK),
        TPMConfig.single(K=3, N=12, L=2, rule=Rule.ANTI_HEBBIAN),
        TPMConfig.tree(K_last=3, N=(6, 2), L=2, rule=Rule.RANDOM_WALK),
        TPMConfig.partial(K=(5, 3), N1=8, L=2, rule=Rule.HEBBIAN),
        TPMConfig.full(K=(4, 3), N1=10, L=2, rule=Rule.HEBBIAN),
        TPMConfig.full(K=(6, 4, 3), N1=6, L=2, rule=Rule.RANDOM_WALK),
    ]
    attacks = [Attack.SIMPLE, Attack.GEOMETRIC, Attack.MAJORITY]
    num_attackers, num_sessions, max_steps, seed = 12, 4, 20_000, 7
    cases = []
    for cfg in nets:
        for kind in (Rng.PHILOX, Rng.SPLITMIX):
            sync_only = simulate_reference(cfg, num_sessions, None, max_steps=max_steps, seed=seed, rng=kind)
            for atk in attacks:
                res = simulate_reference(cfg, num_sessions, AttackConfig(atk, num=num_attackers), max_steps=max_steps,
                                         seed=seed, rng=kind)
                assert torch.equal(res.sync_steps, sync_only.sync_steps), "pass 1 must not depend on the attack"
                matches = (res.overlap * cfg.S).round().long()  # weights equal to A's, per attacker
                cases.append({
                    "rng": kind.name, "seed": seed, "max_steps": max_steps, **net(cfg),
                    "attack": atk.name, "attackers": num_attackers, "majority_wait": 100,
                    "sessions": [{
                        "session": s,
                        "sync_steps": int(res.sync_steps[s]),  # -1 = not synchronised within max_steps
                        "learn_steps": int(res.learn_steps[s]),
                        "attacker_matches": matches[s].tolist() if res.sync_steps[s] >= 0 else None,
                    } for s in range(num_sessions)],
                })
    write(ROOT / "internal/engine/cudaparity/testdata/sessions.json",
          {"source": source, "weights_per_machine_note": "attacker_matches[p] = weights of machine 2+p equal to A's",
           "cases": cases})


def write(path: Path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, separators=(",", ":")) + "\n")
    print(f"wrote {path.relative_to(ROOT)} ({path.stat().st_size // 1024} KiB)")


if __name__ == "__main__":
    main()
