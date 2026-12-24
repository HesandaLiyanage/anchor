package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// withFencedTx executes fn inside a PostgreSQL transaction after locking the run row
// with SELECT ... FOR SHARE and verifying its fencing_token equals expectedToken (D1).
//
// FOR SHARE conflicts with a concurrent ClaimRuns UPDATE (whereas FOR KEY SHARE would not),
// serializing ownership handoff against stale worker writes under READ COMMITTED.
func (s *Store) withFencedTx(
	ctx context.Context,
	runID domain.RunID,
	expectedToken int64,
	fn func(tx pgx.Tx) error,
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin fenced tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if !s.disableFencing {
		var currentToken int64
		err = tx.QueryRow(ctx, `SELECT fencing_token FROM runs WHERE id = $1 FOR SHARE`, string(runID)).Scan(&currentToken)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("fenced tx run %s: %w", runID, domain.ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("lock run %s FOR SHARE: %w", runID, err)
		}
		if currentToken != expectedToken {
			return fmt.Errorf("run %s expected token %d, current %d: %w", runID, expectedToken, currentToken, domain.ErrFenced)
		}
	}

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit fenced tx: %w", err)
	}
	return nil
}
