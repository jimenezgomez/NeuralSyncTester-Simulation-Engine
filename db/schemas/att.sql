CREATE TABLE IF NOT EXISTS attack_sessions (
    id BIGSERIAL PRIMARY KEY,
    network_size INTEGER,
    first_k INTEGER,
    first_n INTEGER,
    last_k INTEGER,
    last_n INTEGER,
    total_k INTEGER,
    total_n INTEGER,
    start_time TIMESTAMPTZ,
    end_time TIMESTAMPTZ,
    stimulate_iterations INTEGER,
    learn_iterations INTEGER,
    k JSONB,
    n JSONB,
    l INTEGER,
    m INTEGER,
    h INTEGER,
    learn_rule TEXT,
    scenario TEXT,
    attack_type TEXT,
    attacker_count INTEGER,
    attacker_overlaps JSONB,
    best_attacker_overlap DOUBLE PRECISION,
    best_attacker_score DOUBLE PRECISION,
    session_status TEXT,
    successful_attackers INTEGER
);

-- Added for parity with cuda-mtpm: attackers whose score (fraction of weights equal to A's) is >= 0.98.
-- Per-attacker success rate = successful_attackers / attacker_count. NULL on rows written before the column existed.
ALTER TABLE attack_sessions ADD COLUMN IF NOT EXISTS successful_attackers INTEGER;

-- Reproducibility (cuda-mtpm parity): generator, seed (NULL if unseeded, e.g. OS_ENTROPY) and session index.
-- A seeded session is replayed by running the same configuration with the same (rng, rng_seed, session_index).
ALTER TABLE attack_sessions ADD COLUMN IF NOT EXISTS rng TEXT;
ALTER TABLE attack_sessions ADD COLUMN IF NOT EXISTS rng_seed NUMERIC(20, 0);
ALTER TABLE attack_sessions ADD COLUMN IF NOT EXISTS session_index BIGINT;
-- Tie-break strategy of the geometric correction (LOWEST_INDEX = cuda-mtpm, RANDOM).
ALTER TABLE attack_sessions ADD COLUMN IF NOT EXISTS tie_break TEXT;

CREATE INDEX IF NOT EXISTS idx_attack_sessions_scnario_attack_h
    ON attack_sessions (scenario, attack_type, h);

CREATE INDEX IF NOT EXISTS idx_attack_sessions_scenario_attack_size
    ON attack_sessions (scenario, attack_type, network_size);

CREATE INDEX IF NOT EXISTS idx_attack_sessions_scenario_attack
    ON attack_sessions (scenario, attack_type);

-- CREATE INDEX idx_attack_sessions_firstn_lastk
--     ON attack_sessions (first_n, last_k);
