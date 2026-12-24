package worker_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/worker"
)

type fakeClaimer struct {
	mu            sync.Mutex
	runs          []domain.Run
	fenceOnHB     bool
	hbCount       atomic.Int64
	releasedCount atomic.Int64
}

func (f *fakeClaimer) ClaimRuns(_ context.Context, _ string, _ time.Duration, _ []string, limit int) ([]domain.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.runs) == 0 {
		return nil, nil
	}
	n := min(limit, len(f.runs))
	out := f.runs[:n]
	f.runs = f.runs[n:]
	return out, nil
}

func (f *fakeClaimer) HeartbeatLease(_ context.Context, _ domain.RunID, _ string, _ int64, _ time.Duration) error {
	f.hbCount.Add(1)
	if f.fenceOnHB {
		return domain.ErrFenced
	}
	return nil
}

func (f *fakeClaimer) ReleaseLease(_ context.Context, _ domain.RunID, _ string, _ int64) error {
	f.releasedCount.Add(1)
	return nil
}

type blockingExecutor struct {
	started   chan struct{}
	cancelled atomic.Bool
}

func (b *blockingExecutor) Execute(ctx context.Context, _ domain.Run) error {
	close(b.started)
	<-ctx.Done()
	b.cancelled.Store(true)
	return ctx.Err()
}

func (b *blockingExecutor) RegisteredAgents() []string {
	return []string{"provision@v1"}
}

func TestHeartbeatFenceCancelsRunContext(t *testing.T) {
	claimer := &fakeClaimer{
		runs:      []domain.Run{{ID: "run-fence-1", FencingToken: 1}},
		fenceOnHB: true,
	}
	exec := &blockingExecutor{started: make(chan struct{})}

	cfg := config.Default().Worker
	cfg.PollInterval = 10 * time.Millisecond
	cfg.LeaseTTL = 60 * time.Millisecond
	cfg.DrainTimeout = 500 * time.Millisecond

	pool := worker.NewPool(cfg, claimer, exec, nil)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() { done <- pool.Run(ctx) }()

	<-exec.started
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !exec.cancelled.Load() {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done

	if !exec.cancelled.Load() {
		t.Fatal("expected run context to be cancelled upon heartbeat ErrFenced")
	}
	if claimer.hbCount.Load() == 0 {
		t.Fatal("expected at least one heartbeat call")
	}
}

func TestGracefulDrainReleasesUnfinishedLeases(t *testing.T) {
	claimer := &fakeClaimer{
		runs: []domain.Run{{ID: "run-drain-1", FencingToken: 1}},
	}
	exec := &blockingExecutor{started: make(chan struct{})}

	cfg := config.Default().Worker
	cfg.PollInterval = 10 * time.Millisecond
	cfg.LeaseTTL = 2 * time.Second
	cfg.DrainTimeout = 80 * time.Millisecond

	pool := worker.NewPool(cfg, claimer, exec, nil)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() { done <- pool.Run(ctx) }()

	<-exec.started
	cancel()
	<-done

	if claimer.releasedCount.Load() != 1 {
		t.Fatalf("expected 1 lease released on drain timeout, got %d", claimer.releasedCount.Load())
	}
}
