package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

func TestLeaseExpiryTakeoverAndHeartbeat(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()

	_, err := store.CreateRun(ctx, ports.CreateRunParams{
		ID:           "run-lease-1",
		AgentName:    "provision",
		AgentVersion: "v1",
		Input:        json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	// Worker registered only for v2 must NOT claim v1 run (D11).
	wrongVer, err := store.ClaimRuns(ctx, "worker-v2", 150*time.Millisecond, []string{"provision@v2"}, 4)
	if err != nil || len(wrongVer) != 0 {
		t.Fatalf("expected 0 claims for unregistered version, got err=%v len=%d", err, len(wrongVer))
	}

	// Worker 1 claims with short TTL.
	claimed1, err := store.ClaimRuns(ctx, "worker-1", 150*time.Millisecond, []string{"provision@v1"}, 4)
	if err != nil || len(claimed1) != 1 {
		t.Fatalf("worker-1 ClaimRuns: err=%v len=%d", err, len(claimed1))
	}
	if claimed1[0].FencingToken != 1 || claimed1[0].Attempt != 1 || claimed1[0].LeaseOwner != "worker-1" {
		t.Fatalf("unexpected first claim: %+v", claimed1[0])
	}

	// Heartbeat succeeds for worker-1.
	if err := store.HeartbeatLease(ctx, "run-lease-1", "worker-1", 1, 150*time.Millisecond); err != nil {
		t.Fatalf("HeartbeatLease worker-1: %v", err)
	}

	// Wait for lease to expire.
	time.Sleep(220 * time.Millisecond)

	// Worker 2 takes over the expired run; fencing_token increments to 2.
	claimed2, err := store.ClaimRuns(ctx, "worker-2", 5*time.Second, []string{"provision@v1"}, 4)
	if err != nil || len(claimed2) != 1 {
		t.Fatalf("worker-2 ClaimRuns takeover: err=%v len=%d", err, len(claimed2))
	}
	if claimed2[0].FencingToken != 2 || claimed2[0].Attempt != 2 || claimed2[0].LeaseOwner != "worker-2" {
		t.Fatalf("unexpected takeover claim: %+v", claimed2[0])
	}

	// Stale worker-1 heartbeat must fail with ErrFenced.
	err = store.HeartbeatLease(ctx, "run-lease-1", "worker-1", 1, 5*time.Second)
	if !errors.Is(err, domain.ErrFenced) {
		t.Fatalf("expected ErrFenced for stale heartbeat, got %v", err)
	}

	// Worker 2 releases lease -> run returns to PENDING and can be claimed immediately.
	if err := store.ReleaseLease(ctx, "run-lease-1", "worker-2", 2); err != nil {
		t.Fatalf("ReleaseLease: %v", err)
	}
	claimed3, err := store.ClaimRuns(ctx, "worker-3", 5*time.Second, []string{"provision@v1"}, 4)
	if err != nil || len(claimed3) != 1 || claimed3[0].FencingToken != 3 {
		t.Fatalf("expected immediate claim after release with token=3, got err=%v claimed=%+v", err, claimed3)
	}
}
