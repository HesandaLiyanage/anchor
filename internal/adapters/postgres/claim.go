package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// ClaimRuns atomically claims up to `limit` PENDING runs or RUNNING runs whose
// lease has expired according to PostgreSQL's clock (D2), filtered to registered
// "agent_name@agent_version" keys when agentKeys is non-empty (D11).
func (s *Store) ClaimRuns(ctx context.Context, workerID string, leaseTTL time.Duration, agentKeys []string, limit int) ([]domain.Run, error) {
	if limit <= 0 {
		return nil, nil
	}

	ttlMillis := leaseTTL.Milliseconds()
	if ttlMillis <= 0 {
		ttlMillis = 1
	}
	if agentKeys == nil {
		agentKeys = []string{}
	}

	const q = `
		WITH candidate AS (
			SELECT id
			FROM runs
			WHERE (
				status = $1
				OR (status = $2 AND lease_expires_at < now())
				OR (status = $7 AND wake_at IS NOT NULL AND wake_at <= now())
			)
			  AND (cardinality($6::text[]) = 0 OR (agent_name || '@' || agent_version) = ANY($6::text[]))
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $3
		)
		UPDATE runs r
		SET status = $2,
		    lease_owner = $4,
		    lease_expires_at = now() + ($5 * interval '1 millisecond'),
		    wake_at = NULL,
		    fencing_token = r.fencing_token + 1,
		    attempt = r.attempt + 1,
		    updated_at = now()
		FROM candidate c
		WHERE r.id = c.id
		RETURNING r.id, r.agent_name, r.agent_version, r.status, r.input, r.output, r.error,
		          r.fencing_token, r.lease_owner, r.lease_expires_at, r.attempt,
		          r.created_at, r.updated_at, r.completed_at
	`

	rows, err := s.pool.Query(ctx, q,
		string(domain.RunStatusPending),
		string(domain.RunStatusRunning),
		limit,
		workerID,
		ttlMillis,
		agentKeys,
		string(domain.RunStatusWaiting),
	)
	if err != nil {
		return nil, fmt.Errorf("claim runs: %w", err)
	}
	defer rows.Close()

	var claimed []domain.Run
	for rows.Next() {
		var run domain.Run
		if err := rows.Scan(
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
		); err != nil {
			return nil, fmt.Errorf("scan claimed run: %w", err)
		}
		claimed = append(claimed, run)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate claimed runs: %w", err)
	}
	return claimed, nil
}
