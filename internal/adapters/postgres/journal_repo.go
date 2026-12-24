package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// AppendJournalEntry atomically verifies fencing_token via FOR SHARE and persists
// one journal entry inside a single transaction (D1).
func (s *Store) AppendJournalEntry(ctx context.Context, entry domain.JournalEntry) error {
	payload := entry.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}

	const q = `
		INSERT INTO journal_entries (
			run_id, seq, step_name, kind, status,
			request_hash, idempotency_key, payload, fencing_token
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (run_id, seq, status) DO UPDATE
		SET payload = EXCLUDED.payload,
		    fencing_token = EXCLUDED.fencing_token
	`
	return s.withFencedTx(ctx, entry.RunID, entry.FencingToken, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, q,
			string(entry.RunID),
			entry.Seq,
			entry.StepName,
			string(entry.Kind),
			string(entry.Status),
			entry.RequestHash,
			entry.IdempotencyKey,
			[]byte(payload),
			entry.FencingToken,
		)
		if err != nil {
			return fmt.Errorf("append journal entry (run=%s seq=%d): %w", entry.RunID, entry.Seq, err)
		}
		return nil
	})
}

// ListJournalEntries returns all journal entries for a run ordered by sequence.
func (s *Store) ListJournalEntries(ctx context.Context, runID domain.RunID) ([]domain.JournalEntry, error) {
	const q = `
		SELECT run_id, seq, step_name, kind, status, request_hash, idempotency_key, payload, fencing_token, created_at
		FROM journal_entries
		WHERE run_id = $1
		ORDER BY seq ASC, created_at ASC
	`
	rows, err := s.pool.Query(ctx, q, string(runID))
	if err != nil {
		return nil, fmt.Errorf("list journal entries (run=%s): %w", runID, err)
	}
	defer rows.Close()

	var entries []domain.JournalEntry
	for rows.Next() {
		var e domain.JournalEntry
		if err := rows.Scan(
			&e.RunID,
			&e.Seq,
			&e.StepName,
			&e.Kind,
			&e.Status,
			&e.RequestHash,
			&e.IdempotencyKey,
			&e.Payload,
			&e.FencingToken,
			&e.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan journal entry: %w", err)
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate journal entries: %w", err)
	}
	return entries, nil
}
