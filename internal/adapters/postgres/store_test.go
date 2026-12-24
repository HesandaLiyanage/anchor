package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/HesandaLiyanage/anchor/internal/adapters/postgres"
	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

func setupStore(t *testing.T) *postgres.Store {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	ctr, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("anchor_test"),
		tcpostgres.WithUsername("anchor"),
		tcpostgres.WithPassword("anchor_test"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		_ = ctr.Terminate(context.Background())
	})

	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("get connection string: %v", err)
	}

	if err := postgres.Migrate(dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	pool, err := postgres.NewPool(ctx, config.DatabaseConfig{DSN: dsn, MaxConns: 10})
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return postgres.NewStore(pool)
}

func TestStoreRunClaimJournalLifecycle(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()

	created, err := store.CreateRun(ctx, ports.CreateRunParams{
		ID:           "run-1",
		AgentName:    "provision",
		AgentVersion: "v1",
		Input:        json.RawMessage(`{"team":"platform"}`),
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if created.Status != domain.RunStatusPending {
		t.Fatalf("expected PENDING, got %s", created.Status)
	}

	claimed, err := store.ClaimRuns(ctx, "worker-1", 5*time.Second, []string{"provision@v1"}, 4)
	if err != nil {
		t.Fatalf("ClaimRuns: %v", err)
	}
	if len(claimed) != 1 || claimed[0].ID != "run-1" {
		t.Fatalf("expected 1 claimed run-1, got %+v", claimed)
	}
	if claimed[0].Status != domain.RunStatusRunning || claimed[0].FencingToken != 1 {
		t.Fatalf("expected RUNNING with token=1, got status=%s token=%d", claimed[0].Status, claimed[0].FencingToken)
	}

	// Second claim should return nothing because run-1 is already RUNNING with active lease.
	claimedAgain, err := store.ClaimRuns(ctx, "worker-2", 5*time.Second, []string{"provision@v1"}, 4)
	if err != nil {
		t.Fatalf("ClaimRuns second: %v", err)
	}
	if len(claimedAgain) != 0 {
		t.Fatalf("expected 0 runs on second claim, got %d", len(claimedAgain))
	}

	err = store.AppendJournalEntry(ctx, domain.JournalEntry{
		RunID:          "run-1",
		Seq:            1,
		StepName:       "plan",
		Kind:           domain.StepKindLLM,
		Status:         domain.EntryStatusResult,
		IdempotencyKey: domain.BuildIdempotencyKey("run-1", 1, "plan"),
		Payload:        json.RawMessage(`{"provider":"aws"}`),
		FencingToken:   claimed[0].FencingToken,
	})
	if err != nil {
		t.Fatalf("AppendJournalEntry: %v", err)
	}

	entries, err := store.ListJournalEntries(ctx, "run-1")
	if err != nil {
		t.Fatalf("ListJournalEntries: %v", err)
	}
	if len(entries) != 1 || entries[0].StepName != "plan" {
		t.Fatalf("unexpected journal entries: %+v", entries)
	}

	if err := store.CompleteRun(ctx, "run-1", claimed[0].FencingToken, json.RawMessage(`{"ok":true}`)); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}

	got, err := store.GetRun(ctx, "run-1")
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	if got.Status != domain.RunStatusCompleted || got.CompletedAt == nil {
		t.Fatalf("expected COMPLETED with completed_at, got %+v", got)
	}
}
