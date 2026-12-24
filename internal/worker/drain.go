package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

type activeLease struct {
	runID        domain.RunID
	fencingToken int64
	cancel       context.CancelFunc
}

type leaseTracker struct {
	mu     sync.Mutex
	active map[domain.RunID]activeLease
}

func newLeaseTracker() *leaseTracker {
	return &leaseTracker{
		active: make(map[domain.RunID]activeLease),
	}
}

func (t *leaseTracker) Add(run domain.Run, cancel context.CancelFunc) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.active[run.ID] = activeLease{
		runID:        run.ID,
		fencingToken: run.FencingToken,
		cancel:       cancel,
	}
}

func (t *leaseTracker) Remove(runID domain.RunID) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.active, runID)
}

func (t *leaseTracker) Snapshot() []activeLease {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]activeLease, 0, len(t.active))
	for _, l := range t.active {
		out = append(out, l)
	}
	return out
}

// drainAndRelease waits up to drainTimeout for in-flight runs to finish naturally.
// Any runs still active after drainTimeout have their contexts cancelled and their
// leases released back to PENDING immediately (D12).
func drainAndRelease(
	wg *sync.WaitGroup,
	tracker *leaseTracker,
	drainTimeout time.Duration,
	claimer ports.Claimer,
	workerID string,
	logger *slog.Logger,
) {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return
	case <-time.After(drainTimeout):
	}

	remaining := tracker.Snapshot()
	for _, lease := range remaining {
		lease.cancel()
	}

	releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	for _, lease := range remaining {
		if err := claimer.ReleaseLease(releaseCtx, lease.runID, workerID, lease.fencingToken); err != nil {
			logger.Warn("release lease during drain failed",
				"worker_id", workerID,
				"run_id", lease.runID,
				"fencing_token", lease.fencingToken,
				"error", err,
			)
		}
	}

	<-done
}
