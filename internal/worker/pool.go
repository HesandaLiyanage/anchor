package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// RunExecutor executes a single claimed run.
type RunExecutor interface {
	Execute(ctx context.Context, run domain.Run) error
}

// Pool polls for claimable runs and executes them concurrently up to cfg.Concurrency.
type Pool struct {
	cfg      config.WorkerConfig
	claimer  ports.Claimer
	executor RunExecutor
	logger   *slog.Logger
}

// NewPool constructs a worker Pool.
func NewPool(cfg config.WorkerConfig, claimer ports.Claimer, executor RunExecutor, logger *slog.Logger) *Pool {
	if logger == nil {
		logger = slog.Default()
	}
	return &Pool{
		cfg:      cfg,
		claimer:  claimer,
		executor: executor,
		logger:   logger,
	}
}

// Run blocks polling for work until ctx is cancelled, then waits for in-flight runs to finish.
func (p *Pool) Run(ctx context.Context) error {
	sem := make(chan struct{}, p.cfg.Concurrency)
	var wg sync.WaitGroup

	ticker := time.NewTicker(p.cfg.PollInterval)
	defer ticker.Stop()

	for {
		available := cap(sem) - len(sem)
		if available > 0 {
			limit := min(available, p.cfg.ClaimBatchSize)
			runs, err := p.claimer.ClaimRuns(ctx, p.cfg.ID, p.cfg.LeaseTTL, limit)
			if err != nil {
				if ctx.Err() == nil {
					p.logger.Error("claim runs failed", "worker_id", p.cfg.ID, "error", err)
				}
			} else {
				for _, run := range runs {
					sem <- struct{}{}
					wg.Add(1)
					go func(r domain.Run) {
						defer wg.Done()
						defer func() { <-sem }()
						if execErr := p.executor.Execute(ctx, r); execErr != nil {
							p.logger.Error("execute run failed",
								"worker_id", p.cfg.ID,
								"run_id", r.ID,
								"error", execErr,
							)
						}
					}(run)
				}
				if len(runs) == limit {
					continue
				}
			}
		}

		select {
		case <-ctx.Done():
			wg.Wait()
			return nil
		case <-ticker.C:
		}
	}
}
