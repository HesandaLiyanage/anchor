package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/ports"
)

func TestSignalsWakeWaitingRunAndDuplicateIsNoop(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()

	_, err := store.CreateRun(ctx, ports.CreateRunParams{
		ID:           "run-sig-1",
		AgentName:    "provision",
		AgentVersion: "v1",
		Input:        json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	c1, err := store.ClaimRuns(ctx, "w1", 5*time.Second, []string{"provision@v1"}, 1)
	if err != nil || len(c1) != 1 {
		t.Fatalf("claim1: err=%v len=%d", err, len(c1))
	}

	farFuture := time.Now().Add(24 * time.Hour)
	if err := store.SuspendRun(ctx, "run-sig-1", 1, &farFuture); err != nil {
		t.Fatalf("SuspendRun: %v", err)
	}

	// Deliver signal once, then deliver duplicate with different payload (must be no-op).
	if err := store.DeliverSignal(ctx, "run-sig-1", "approval", json.RawMessage(`{"approved":true}`)); err != nil {
		t.Fatalf("DeliverSignal 1: %v", err)
	}
	if err := store.DeliverSignal(ctx, "run-sig-1", "approval", json.RawMessage(`{"approved":false}`)); err != nil {
		t.Fatalf("DeliverSignal 2 (dup): %v", err)
	}

	sig, found, err := store.GetSignal(ctx, "run-sig-1", "approval")
	if err != nil || !found {
		t.Fatalf("GetSignal: found=%v err=%v", found, err)
	}
	if string(sig.Payload) != `{"approved": true}` && string(sig.Payload) != `{"approved":true}` {
		t.Fatalf("expected original payload preserved on duplicate delivery, got %s", string(sig.Payload))
	}

	// Run was woken to PENDING -> claimable immediately.
	c2, err := store.ClaimRuns(ctx, "w2", 5*time.Second, []string{"provision@v1"}, 1)
	if err != nil || len(c2) != 1 || c2[0].FencingToken != 2 {
		t.Fatalf("expected immediate claim after signal wake with token=2, got err=%v c2=%+v", err, c2)
	}
}

func TestDueTimerIsClaimedByClaimRuns(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()

	_, err := store.CreateRun(ctx, ports.CreateRunParams{
		ID:           "run-timer-1",
		AgentName:    "provision",
		AgentVersion: "v1",
		Input:        json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	_, err = store.ClaimRuns(ctx, "w1", 5*time.Second, []string{"provision@v1"}, 1)
	if err != nil {
		t.Fatalf("claim1: %v", err)
	}

	wakeAt := time.Now().Add(120 * time.Millisecond)
	if err := store.SuspendRun(ctx, "run-timer-1", 1, &wakeAt); err != nil {
		t.Fatalf("SuspendRun: %v", err)
	}

	// Not due yet.
	early, err := store.ClaimRuns(ctx, "w2", 5*time.Second, []string{"provision@v1"}, 1)
	if err != nil || len(early) != 0 {
		t.Fatalf("expected 0 claims before wake_at, got err=%v len=%d", err, len(early))
	}

	time.Sleep(180 * time.Millisecond)

	// Due now -> claimed automatically without a separate sweeper (D2).
	due, err := store.ClaimRuns(ctx, "w2", 5*time.Second, []string{"provision@v1"}, 1)
	if err != nil || len(due) != 1 || due[0].FencingToken != 2 {
		t.Fatalf("expected due timer claimed with token=2, got err=%v due=%+v", err, due)
	}
}
