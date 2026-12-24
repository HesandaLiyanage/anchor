package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// CreateRun inserts a new PENDING run into PostgreSQL. If IdempotencyKey is non-empty
// and already exists, the existing run is returned without creating a duplicate.
func (s *Store) CreateRun(ctx context.Context, params ports.CreateRunParams) (domain.Run, error) {
	input := params.Input
	if len(input) == 0 {
		input = json.RawMessage(`{}`)
	}
	version := params.AgentVersion
	if version == "" {
		version = "v1"
	}

	var idemKey *string
	if params.IdempotencyKey != "" {
		k := params.IdempotencyKey
		idemKey = &k
	}

	const insertQ = `
		INSERT INTO runs (id, agent_name, agent_version, status, input, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (idempotency_key) WHERE idempotency_key IS NOT NULL AND idempotency_key <> ''
		DO NOTHING
		RETURNING id, agent_name, agent_version, status, input, output, error,
		          fencing_token, lease_owner, lease_expires_at, attempt,
		          created_at, updated_at, completed_at
	`
	var run domain.Run
	err := s.pool.QueryRow(ctx, insertQ,
		string(params.ID),
		params.AgentName,
		version,
		string(domain.RunStatusPending),
		[]byte(input),
		idemKey,
	).Scan(
		&run.ID,
		&run.AgentName,
		&run.AgentVersion,
		&run.Status,
		&run.Input,
		&run.Output,
		&run.Error,
		&run.FencingToken,
		&run.LeaseOwner,
		&run.LeaseExpiresAt,
		&run.Attempt,
		&run.CreatedAt,
		&run.UpdatedAt,
		&run.CompletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) && idemKey != nil {
		const selectQ = `
			SELECT id, agent_name, agent_version, status, input, output, error,
			       fencing_token, lease_owner, lease_expires_at, attempt,
			       created_at, updated_at, completed_at
			FROM runs
			WHERE idempotency_key = $1
		`
		err = s.pool.QueryRow(ctx, selectQ, *idemKey).Scan(
			&run.ID,
			&run.AgentName,
			&run.AgentVersion,
			&run.Status,
			&run.Input,
			&run.Output,
			&run.Error,
			&run.FencingToken,
			&run.LeaseOwner,
			&run.LeaseExpiresAt,
			&run.Attempt,
			&run.CreatedAt,
			&run.UpdatedAt,
			&run.CompletedAt,
		)
	}
	if err != nil {
		return domain.Run{}, fmt.Errorf("create run: %w", err)
	}
	return run, nil
}

// GetRun retrieves a single run by ID.
func (s *Store) GetRun(ctx context.Context, id domain.RunID) (domain.Run, error) {
	const q = `
		SELECT id, agent_name, agent_version, status, input, output, error,
		       fencing_token, lease_owner, lease_expires_at, attempt,
		       created_at, updated_at, completed_at
		FROM runs
		WHERE id = $1
	`
	var run domain.Run
	err := s.pool.QueryRow(ctx, q, string(id)).Scan(
		&run.ID,
		&run.AgentName,
		&run.AgentVersion,
		&run.Status,
		&run.Input,
		&run.Output,
		&run.Error,
		&run.FencingToken,
		&run.LeaseOwner,
		&run.LeaseExpiresAt,
		&run.Attempt,
		&run.CreatedAt,
		&run.UpdatedAt,
		&run.CompletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Run{}, fmt.Errorf("get run %s: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return domain.Run{}, fmt.Errorf("get run %s: %w", id, err)
	}
	return run, nil
}

// CompleteRun marks a run COMPLETED and stores its JSON output if fencingToken matches (D1).
func (s *Store) CompleteRun(ctx context.Context, id domain.RunID, fencingToken int64, output json.RawMessage) error {
	if len(output) == 0 {
		output = json.RawMessage(`{}`)
	}
	if s.disableFencing {
		const q = `UPDATE runs SET status = $2, output = $3, lease_owner = '', lease_expires_at = NULL, updated_at = now(), completed_at = now() WHERE id = $1`
		_, err := s.pool.Exec(ctx, q, string(id), string(domain.RunStatusCompleted), []byte(output))
		return err
	}
	const q = `
		UPDATE runs
		SET status = $2,
		    output = $3,
		    lease_owner = '',
		    lease_expires_at = NULL,
		    updated_at = now(),
		    completed_at = now()
		WHERE id = $1
		  AND fencing_token = $4
	`
	tag, err := s.pool.Exec(ctx, q, string(id), string(domain.RunStatusCompleted), []byte(output), fencingToken)
	if err != nil {
		return fmt.Errorf("complete run %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("complete run %s (token=%d): %w", id, fencingToken, domain.ErrFenced)
	}
	return nil
}

// FailRun marks a run FAILED and records its error message if fencingToken matches (D1).
func (s *Store) FailRun(ctx context.Context, id domain.RunID, fencingToken int64, errMsg string) error {
	const q = `
		UPDATE runs
		SET status = $2,
		    error = $3,
		    lease_owner = '',
		    lease_expires_at = NULL,
		    updated_at = now(),
		    completed_at = now()
		WHERE id = $1
		  AND fencing_token = $4
	`
	tag, err := s.pool.Exec(ctx, q, string(id), string(domain.RunStatusFailed), errMsg, fencingToken)
	if err != nil {
		return fmt.Errorf("fail run %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("fail run %s (token=%d): %w", id, fencingToken, domain.ErrFenced)
	}
	return nil
}

// MarkNeedsAttention transitions a run to NEEDS_ATTENTION if fencingToken matches (D1).
func (s *Store) MarkNeedsAttention(ctx context.Context, id domain.RunID, fencingToken int64, reason string) error {
	const q = `
		UPDATE runs
		SET status = $2,
		    error = $3,
		    lease_owner = '',
		    lease_expires_at = NULL,
		    updated_at = now(),
		    completed_at = now()
		WHERE id = $1
		  AND fencing_token = $4
	`
	tag, err := s.pool.Exec(ctx, q, string(id), string(domain.RunStatusNeedsAttention), reason, fencingToken)
	if err != nil {
		return fmt.Errorf("mark needs_attention %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("mark needs_attention %s (token=%d): %w", id, fencingToken, domain.ErrFenced)
	}
	return nil
}

// SuspendRun transitions a RUNNING run to WAITING with an optional wake_at timer,
// releasing the worker lease immediately if fencingToken matches (D4).
func (s *Store) SuspendRun(ctx context.Context, id domain.RunID, fencingToken int64, wakeAt *time.Time) error {
	const q = `
		UPDATE runs
		SET status = $2,
		    wake_at = $3,
		    lease_owner = '',
		    lease_expires_at = NULL,
		    updated_at = now()
		WHERE id = $1
		  AND fencing_token = $4
	`
	tag, err := s.pool.Exec(ctx, q, string(id), string(domain.RunStatusWaiting), wakeAt, fencingToken)
	if err != nil {
		return fmt.Errorf("suspend run %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("suspend run %s (token=%d): %w", id, fencingToken, domain.ErrFenced)
	}
	return nil
}
