package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// DeliverSignal atomically inserts a signal (idempotent on (run_id, name)) and wakes
// a WAITING run back to PENDING in a single transaction (D9).
func (s *Store) DeliverSignal(ctx context.Context, runID domain.RunID, name string, payload json.RawMessage) error {
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin deliver signal tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runs WHERE id = $1)`, string(runID)).Scan(&exists); err != nil {
		return fmt.Errorf("check run %s exists: %w", runID, err)
	}
	if !exists {
		return fmt.Errorf("deliver signal to run %s: %w", runID, domain.ErrNotFound)
	}

	const insertQ = `
		INSERT INTO signals (run_id, name, payload)
		VALUES ($1, $2, $3)
		ON CONFLICT (run_id, name) DO NOTHING
	`
	if _, err := tx.Exec(ctx, insertQ, string(runID), name, []byte(payload)); err != nil {
		return fmt.Errorf("insert signal (%s/%s): %w", runID, name, err)
	}

	const wakeQ = `
		UPDATE runs
		SET status = $2,
		    wake_at = NULL,
		    updated_at = now()
		WHERE id = $1
		  AND status = $3
	`
	if _, err := tx.Exec(ctx, wakeQ, string(runID), string(domain.RunStatusPending), string(domain.RunStatusWaiting)); err != nil {
		return fmt.Errorf("wake waiting run %s: %w", runID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit deliver signal tx: %w", err)
	}
	return nil
}

// GetSignal retrieves a delivered signal for (runID, name), returning found=false if absent.
func (s *Store) GetSignal(ctx context.Context, runID domain.RunID, name string) (domain.Signal, bool, error) {
	const q = `
		SELECT run_id, name, payload, created_at
		FROM signals
		WHERE run_id = $1 AND name = $2
	`
	var sig domain.Signal
	err := s.pool.QueryRow(ctx, q, string(runID), name).Scan(
		&sig.RunID,
		&sig.Name,
		&sig.Payload,
		&sig.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Signal{}, false, nil
	}
	if err != nil {
		return domain.Signal{}, false, fmt.Errorf("get signal (%s/%s): %w", runID, name, err)
	}
	return sig, true, nil
}
