package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// startHeartbeat renews a run's lease every leaseTTL/3 until stopCtx is done.
// If HeartbeatLease returns domain.ErrFenced, onFenced is called immediately (D7).
func startHeartbeat(
	stopCtx context.Context,
	claimer ports.Claimer,
	workerID string,
	run domain.Run,
	leaseTTL time.Duration,
	onFenced context.CancelFunc,
	logger *slog.Logger,
) (done <-chan struct{}) {
	interval := leaseTTL / 3
	if interval < 20*time.Millisecond {
		interval = 20 * time.Millisecond
	}

	ch := make(chan struct{})
	go func() {
		defer close(ch)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-stopCtx.Done():
				return
			case <-ticker.C:
				hbCtx, cancel := context.WithTimeout(stopCtx, interval)
				err := claimer.HeartbeatLease(hbCtx, run.ID, workerID, run.FencingToken, leaseTTL)
				cancel()
				if err == nil {
					continue
				}
				if errors.Is(err, domain.ErrFenced) {
					logger.Warn("lease fenced during heartbeat; cancelling run",
						"worker_id", workerID,
						"run_id", run.ID,
						"fencing_token", run.FencingToken,
					)
					onFenced()
					return
				}
				if stopCtx.Err() == nil {
					logger.Warn("heartbeat failed",
						"worker_id", workerID,
						"run_id", run.ID,
						"error", err,
					)
				}
			}
		}
	}()
	return ch
}
