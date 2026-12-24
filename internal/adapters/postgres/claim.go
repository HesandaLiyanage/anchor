package postgres

import (
	"context"
	"fmt"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// ClaimRuns atomically claims up to `limit` PENDING runs using SKIP LOCKED
// and increments each claimed run's fencing_token.
func (s *Store) ClaimRuns(ctx context.Context, _ string, limit int) ([]domain.Run, error) {
	if limit <= 0 {
		return nil, nil
	}

	const q = `
		WITH candidate AS (
			SELECT id
			FROM runs
			WHERE status = $1
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $2
		)
		UPDATE runs r
		SET status = $3,
		    fencing_token = r.fencing_token + 1,
		    updated_at = now()
		FROM candidate c
		WHERE r.id = c.id
		RETURNING r.id, r.agent_name, r.agent_version, r.status, r.input, r.output, r.error, r.fencing_token, r.created_at, r.updated_at, r.completed_at
	`

	rows, err := s.pool.Query(ctx, q,
		string(domain.RunStatusPending),
		limit,
		string(domain.RunStatusRunning),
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
