package dbmanager

import (
	"context"
	"database/sql"
	"encoding/json"
)

func InsertSyncSessions(ctx context.Context, db *sql.DB, sessions []SyncSessionLog) error {
	if len(sessions) == 0 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO sync_sessions (
			network_size, first_k, first_n, last_k, last_n,
			start_time, end_time, stimulate_iterations, learn_iterations,
			k, n, l, m, h, learn_rule, scenario,
			initial_state, final_state, session_status,
			rng, rng_seed, session_index
		) VALUES (
			$1,$2,$3,$4,$5,
			$6,$7,$8,$9,
			$10,$11,$12,$13,$14,$15,$16,
			$17,$18,$19,
			$20,$21,$22
		)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, s := range sessions {
		kBytes, _ := json.Marshal(s.K)
		nBytes, _ := json.Marshal(s.N)
		initBytes, _ := json.Marshal(s.InitialState)
		finalBytes, _ := json.Marshal(s.FinalState)

		_, err = stmt.ExecContext(ctx,
			s.NetworkSize, s.FirstK, s.FirstN, s.LastK, s.LastN,
			s.StartTime, s.EndTime, s.StimulateIterations, s.LearnIterations,
			kBytes, nBytes, s.L, s.M, s.H, s.LearnRule, s.Scenario,
			initBytes, finalBytes, s.SessionStatus,
			s.RNG, s.RNGSeed, s.SessionIndex,
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// InsertAttackSessions inserts one or more AttackSessionLog entries into the DB
func InsertAttackSessions(ctx context.Context, db *sql.DB, sessions []AttackSessionLog) error {
	if len(sessions) == 0 {
		return nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO attack_sessions (
			network_size, first_k, first_n, last_k, last_n, total_k, total_n,
			start_time, end_time, stimulate_iterations, learn_iterations,
			k, n, l, m, h, learn_rule, scenario,
			attack_type, attacker_count, attacker_overlaps, best_attacker_overlap, best_attacker_score, session_status, successful_attackers,
			rng, rng_seed, session_index, tie_break
		) VALUES (
			$1,$2,$3,$4,$5, $6, $7,
			$8,$9,$10,$11,
			$12,$13,$14,$15,$16,$17,$18,
			$19,$20,$21,$22, $23, $24, $25,
			$26, $27, $28, $29
		)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, s := range sessions {
		kBytes, _ := json.Marshal(s.K)
		nBytes, _ := json.Marshal(s.N)

		_, err = stmt.ExecContext(ctx,
			s.NetworkSize, s.FirstK, s.FirstN, s.LastK, s.LastN, s.TotalK, s.TotalN,
			s.StartTime, s.EndTime, s.StimulateIterations, s.LearnIterations,
			kBytes, nBytes, s.L, s.M, s.H, s.LearnRule, s.Scenario,
			s.AttackType, s.AttackerCountLimit, s.AttackerOverlaps, s.BestAttackerOverlap, s.BestAttackerScore, s.SessionStatus, s.SuccessfulAttackers,
			s.RNG, s.RNGSeed, s.SessionIndex, s.TieBreak,
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}
