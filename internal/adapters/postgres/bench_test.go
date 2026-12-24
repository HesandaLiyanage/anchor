package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/HesandaLiyanage/anchor/internal/adapters/postgres"
	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

func setupBenchStore(b *testing.B) *postgres.Store {
	b.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	ctr, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("anchor_bench"),
		tcpostgres.WithUsername("anchor"),
		tcpostgres.WithPassword("anchor_bench"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		b.Fatalf("start postgres container: %v", err)
	}
	b.Cleanup(func() {
		_ = ctr.Terminate(context.Background())
	})

	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		b.Fatalf("connection string: %v", err)
	}
	if err := postgres.Migrate(dsn); err != nil {
		b.Fatalf("migrate: %v", err)
	}
	pool, err := postgres.NewPool(ctx, config.DatabaseConfig{DSN: dsn, MaxConns: 20})
	if err != nil {
		b.Fatalf("new pool: %v", err)
	}
	b.Cleanup(pool.Close)
	return postgres.NewStore(pool)
}

func BenchmarkFencedAppend(b *testing.B) {
	store := setupBenchStore(b)
	ctx := context.Background()

	if _, err := store.CreateRun(ctx, ports.CreateRunParams{
		ID:           "run-bench-append",
		AgentName:    "provision",
		AgentVersion: "v1",
		Input:        json.RawMessage(`{}`),
	}); err != nil {
		b.Fatal(err)
	}
	claimed, err := store.ClaimRuns(ctx, "bench-w1", time.Minute, []string{"provision@v1"}, 1)
	if err != nil || len(claimed) != 1 {
		b.Fatalf("claim: err=%v len=%d", err, len(claimed))
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		err := store.AppendJournalEntry(ctx, domain.JournalEntry{
			RunID:          "run-bench-append",
			Seq:            i + 1,
			StepName:       "step",
			Kind:           domain.StepKindTool,
			Status:         domain.EntryStatusResult,
			IdempotencyKey: fmt.Sprintf("run-bench-append:%d:step", i+1),
			Payload:        json.RawMessage(`{"status":"applied"}`),
			FencingToken:   claimed[0].FencingToken,
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkClaimRuns(b *testing.B) {
	store := setupBenchStore(b)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		id := domain.RunID(fmt.Sprintf("run-bench-claim-%d", i))
		if _, err := store.CreateRun(ctx, ports.CreateRunParams{
			ID:           id,
			AgentName:    "provision",
			AgentVersion: "v1",
			Input:        json.RawMessage(`{}`),
		}); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()

		claimed, err := store.ClaimRuns(ctx, "bench-w1", 5*time.Second, []string{"provision@v1"}, 1)
		if err != nil || len(claimed) != 1 {
			b.Fatalf("claim %d failed: err=%v len=%d", i, err, len(claimed))
		}
	}
}
