package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

func TestFencedWritesRejectStaleToken(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()

	_, err := store.CreateRun(ctx, ports.CreateRunParams{
		ID:           "run-fenced-1",
		AgentName:    "provision",
		AgentVersion: "v1",
		Input:        json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	c1, err := store.ClaimRuns(ctx, "w1", 50*time.Millisecond, []string{"provision@v1"}, 1)
	if err != nil || len(c1) != 1 || c1[0].FencingToken != 1 {
		t.Fatalf("first claim failed: err=%v c1=%+v", err, c1)
	}

	time.Sleep(80 * time.Millisecond)

	c2, err := store.ClaimRuns(ctx, "w2", 5*time.Second, []string{"provision@v1"}, 1)
	if err != nil || len(c2) != 1 || c2[0].FencingToken != 2 {
		t.Fatalf("takeover claim failed: err=%v c2=%+v", err, c2)
	}

	// Stale token=1 journal append MUST fail with ErrFenced.
	err = store.AppendJournalEntry(ctx, domain.JournalEntry{
		RunID:        "run-fenced-1",
		Seq:          1,
		StepName:     "plan",
		Kind:         domain.StepKindLLM,
		Status:       domain.EntryStatusResult,
		Payload:      json.RawMessage(`{"stale":true}`),
		FencingToken: 1,
	})
	if !errors.Is(err, domain.ErrFenced) {
		t.Fatalf("expected ErrFenced on stale journal append, got %v", err)
	}

	// Stale CompleteRun / FailRun / MarkNeedsAttention MUST fail with ErrFenced.
	if err := store.CompleteRun(ctx, "run-fenced-1", 1, json.RawMessage(`{}`)); !errors.Is(err, domain.ErrFenced) {
		t.Fatalf("expected ErrFenced on stale CompleteRun, got %v", err)
	}
	if err := store.FailRun(ctx, "run-fenced-1", 1, "boom"); !errors.Is(err, domain.ErrFenced) {
		t.Fatalf("expected ErrFenced on stale FailRun, got %v", err)
	}
	if err := store.MarkNeedsAttention(ctx, "run-fenced-1", 1, "drift"); !errors.Is(err, domain.ErrFenced) {
		t.Fatalf("expected ErrFenced on stale MarkNeedsAttention, got %v", err)
	}

	// Current token=2 write succeeds.
	if err := store.CompleteRun(ctx, "run-fenced-1", 2, json.RawMessage(`{"ok":true}`)); err != nil {
		t.Fatalf("CompleteRun with current token=2 failed: %v", err)
	}
}

// TestFencedAppendVsClaimRace200Iters proves D1: under concurrent ClaimRuns (token 1 -> 2)
// and AppendJournalEntry (token 1), FOR SHARE serializes the two transactions so a stale
// write NEVER commits after the claim bumps the token.
func TestFencedAppendVsClaimRace200Iters(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()

	const iterations = 200
	var fencedCount, preClaimCount int

	for i := 0; i < iterations; i++ {
		runID := domain.RunID(fmt.Sprintf("run-race-%d", i))
		if _, err := store.CreateRun(ctx, ports.CreateRunParams{
			ID:           runID,
			AgentName:    "provision",
			AgentVersion: "v1",
			Input:        json.RawMessage(`{}`),
		}); err != nil {
			t.Fatalf("iter %d CreateRun: %v", i, err)
		}

		// Claim with 1ms lease TTL so it expires immediately.
		c1, err := store.ClaimRuns(ctx, "w1", time.Millisecond, []string{"provision@v1"}, 1)
		if err != nil || len(c1) != 1 || c1[0].FencingToken != 1 {
			t.Fatalf("iter %d claim1: err=%v len=%d", i, err, len(c1))
		}
		time.Sleep(3 * time.Millisecond)

		var (
			wg        sync.WaitGroup
			appendErr error
			claimed2  []domain.Run
			claimErr  error
		)
		start := make(chan struct{})

		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			claimed2, claimErr = store.ClaimRuns(ctx, "w2", 5*time.Second, []string{"provision@v1"}, 1)
		}()
		go func() {
			defer wg.Done()
			<-start
			appendErr = store.AppendJournalEntry(ctx, domain.JournalEntry{
				RunID:        runID,
				Seq:          1,
				StepName:     "plan",
				Kind:         domain.StepKindLLM,
				Status:       domain.EntryStatusResult,
				Payload:      json.RawMessage(`{"writer":"w1"}`),
				FencingToken: 1,
			})
		}()
		close(start)
		wg.Wait()

		if claimErr != nil {
			t.Fatalf("iter %d claim2 error: %v", i, claimErr)
		}
		if len(claimed2) == 0 {
			// SKIP LOCKED skipped the row while AppendJournalEntry held FOR SHARE (proving D1 serialization!).
			// That means AppendJournalEntry MUST have succeeded with token=1, and the next ClaimRuns takes token=2.
			if appendErr != nil {
				t.Fatalf("iter %d: claim2 skipped locked row but appendErr=%v", i, appendErr)
			}
			claimed2, claimErr = store.ClaimRuns(ctx, "w2", 5*time.Second, []string{"provision@v1"}, 1)
			if claimErr != nil || len(claimed2) != 1 || claimed2[0].FencingToken != 2 {
				t.Fatalf("iter %d retry claim2 failed: err=%v claimed=%+v", i, claimErr, claimed2)
			}
		} else if len(claimed2) != 1 || claimed2[0].FencingToken != 2 {
			t.Fatalf("iter %d claim2 unexpected: %+v", i, claimed2)
		}

		if errors.Is(appendErr, domain.ErrFenced) {
			fencedCount++
			entries, err := store.ListJournalEntries(ctx, runID)
			if err != nil {
				t.Fatalf("iter %d ListJournalEntries: %v", i, err)
			}
			if len(entries) != 0 {
				t.Fatalf("iter %d: append returned ErrFenced but journal has %d entries", i, len(entries))
			}
		} else if appendErr == nil {
			preClaimCount++
			// If w1 appended before w2's claim, verify w2 sees token=2 and stale token=1 is now fenced.
			err := store.AppendJournalEntry(ctx, domain.JournalEntry{
				RunID:        runID,
				Seq:          2,
				StepName:     "price",
				Kind:         domain.StepKindTool,
				Status:       domain.EntryStatusResult,
				Payload:      json.RawMessage(`{"stale":true}`),
				FencingToken: 1,
			})
			if !errors.Is(err, domain.ErrFenced) {
				t.Fatalf("iter %d: post-claim stale append expected ErrFenced, got %v", i, err)
			}
		} else {
			t.Fatalf("iter %d: unexpected appendErr: %v", i, appendErr)
		}
	}

	t.Logf("200-iter race complete: fenced=%d pre_claim=%d", fencedCount, preClaimCount)
}
