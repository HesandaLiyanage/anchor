package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// HeartbeatLease extends lease_expires_at using PostgreSQL's clock if and only if
// the caller still owns the current fencing_token and the run is RUNNING.
func (s *Store) HeartbeatLease(ctx context.Context, id domain.RunID, workerID string, fencingToken int64, leaseTTL time.Duration) error {
	ttlMillis := leaseTTL.Milliseconds()
	if ttlMillis <= 0 {
		ttlMillis = 1
	}

	const q = `
		UPDATE runs
		SET lease_expires_at = now() + ($4 * interval '1 millisecond'),
		    updated_at = now()
		WHERE id = $1
		  AND status = $2
		  AND lease_owner = $3
		  AND fencing_token = $5
	`
	tag, err := s.pool.Exec(ctx, q,
		string(id),
		string(domain.RunStatusRunning),
		workerID,
		ttlMillis,
		fencingToken,
	)
	if err != nil {
		return fmt.Errorf("heartbeat lease %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		if s.disableFencing {
			return nil
		}
		return fmt.Errorf("heartbeat lease %s (token=%d): %w", id, fencingToken, domain.ErrFenced)
	}
	return nil
}

// ReleaseLease returns a RUNNING run to PENDING immediately during graceful drain (D12)
// so another worker can pick it up without waiting for lease_expires_at.
func (s *Store) ReleaseLease(ctx context.Context, id domain.RunID, workerID string, fencingToken int64) error {
	const q = `
		UPDATE runs
		SET status = $2,
		    lease_owner = '',
		    lease_expires_at = NULL,
		    updated_at = now()
		WHERE id = $1
		  AND status = $3
		  AND lease_owner = $4
		  AND fencing_token = $5
	`
	tag, err := s.pool.Exec(ctx, q,
		string(id),
		string(domain.RunStatusPending),
		string(domain.RunStatusRunning),
		workerID,
		fencingToken,
	)
	if err != nil {
		return fmt.Errorf("release lease %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("release lease %s (token=%d): %w", id, fencingToken, domain.ErrFenced)
	}
	return nil
}
