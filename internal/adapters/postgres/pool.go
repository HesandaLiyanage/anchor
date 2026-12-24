package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HesandaLiyanage/anchor/internal/config"
)

// Store implements Anchor's persistence ports backed by PostgreSQL.
type Store struct {
	pool           *pgxpool.Pool
	disableFencing bool
}

// NewPool creates and pings a pgx connection pool from DatabaseConfig.
func NewPool(ctx context.Context, cfg config.DatabaseConfig) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("parse postgres dsn: %w", err)
	}
	poolCfg.MaxConns = cfg.MaxConns
	if poolCfg.ConnConfig.RuntimeParams == nil {
		poolCfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	// Prevent a SIGSTOPped / frozen worker from holding a FOR SHARE row lock indefinitely
	// and starving SKIP LOCKED lease takeover.
	poolCfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "1500"
	poolCfg.ConnConfig.RuntimeParams["statement_timeout"] = "10000"

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return pool, nil
}

// NewStore wraps an existing pgxpool.Pool in a Store with DB fencing enabled.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// WithFencingDisabled disables DB fencing checks for ablation baselines (D14).
func (s *Store) WithFencingDisabled() *Store {
	s.disableFencing = true
	return s
}

// Ping verifies database connectivity.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}
