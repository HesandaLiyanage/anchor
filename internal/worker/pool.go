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

// RunExecutor executes a single claimed run and reports its registered agent keys.
type RunExecutor interface {
	Execute(ctx context.Context, run domain.Run) error
	RegisteredAgents() []string
}

// Pool polls for claimable runs, heartbeats active leases, and drains gracefully on shutdown.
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

// Run blocks polling for work until ctx is cancelled, then drains in-flight runs
// and releases any unfinished leases immediately (D12).
func (p *Pool) Run(ctx context.Context) error {
	sem := make(chan struct{}, p.cfg.Concurrency)
	tracker := newLeaseTracker()
	var wg sync.WaitGroup

	ticker := time.NewTicker(p.cfg.PollInterval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			drainAndRelease(&wg, tracker, p.cfg.DrainTimeout, p.claimer, p.cfg.ID, p.logger)
			return nil
		}

		available := cap(sem) - len(sem)
		if available > 0 {
			limit := min(available, p.cfg.ClaimBatchSize)
			runs, err := p.claimer.ClaimRuns(ctx, p.cfg.ID, p.cfg.LeaseTTL, p.executor.RegisteredAgents(), limit)
			if err != nil {
				if ctx.Err() == nil {
					p.logger.Error("claim runs failed", "worker_id", p.cfg.ID, "error", err)
				}
			} else {
				for _, run := range runs {
					sem <- struct{}{}
					wg.Add(1)
					go p.runOne(run, sem, tracker, &wg)
				}
				if len(runs) == limit {
					continue
				}
			}
		}

		select {
		case <-ctx.Done():
			drainAndRelease(&wg, tracker, p.cfg.DrainTimeout, p.claimer, p.cfg.ID, p.logger)
			return nil
		case <-ticker.C:
		}
	}
}

func (p *Pool) runOne(run domain.Run, sem chan struct{}, tracker *leaseTracker, wg *sync.WaitGroup) {
	defer wg.Done()
	defer func() { <-sem }()

	// Each run gets a dedicated context so graceful drain can finish in-flight work
	// after the pool stop context is cancelled, while heartbeat fence loss can cancel it immediately.
	runCtx, cancelRun := context.WithCancel(context.Background())
	defer cancelRun()

	tracker.Add(run, cancelRun)
	defer tracker.Remove(run.ID)

	hbCtx, stopHB := context.WithCancel(context.Background())
	hbDone := startHeartbeat(hbCtx, p.claimer, p.cfg.ID, run, p.cfg.LeaseTTL, cancelRun, p.logger)

	if err := p.executor.Execute(runCtx, run); err != nil {
		p.logger.Error("execute run failed",
			"worker_id", p.cfg.ID,
			"run_id", run.ID,
			"fencing_token", run.FencingToken,
			"error", err,
		)
	}

	stopHB()
	<-hbDone
}
