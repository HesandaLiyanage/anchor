package ports

import (
	"context"
	"encoding/json"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// CreateRunParams carries inputs required to enqueue a new run.
type CreateRunParams struct {
	ID             domain.RunID
	AgentName      string
	AgentVersion   string
	IdempotencyKey string
	Input          json.RawMessage
}

// RunStore persists and retrieves runs.
type RunStore interface {
	CreateRun(ctx context.Context, params CreateRunParams) (domain.Run, error)
	GetRun(ctx context.Context, id domain.RunID) (domain.Run, error)
	CompleteRun(ctx context.Context, id domain.RunID, fencingToken int64, output json.RawMessage) error
	FailRun(ctx context.Context, id domain.RunID, fencingToken int64, errMsg string) error
	MarkNeedsAttention(ctx context.Context, id domain.RunID, fencingToken int64, reason string) error
	SuspendRun(ctx context.Context, id domain.RunID, fencingToken int64, wakeAt *time.Time) error
}

// SignalStore delivers and reads durable external signals for a run (D9).
type SignalStore interface {
	DeliverSignal(ctx context.Context, runID domain.RunID, name string, payload json.RawMessage) error
	GetSignal(ctx context.Context, runID domain.RunID, name string) (domain.Signal, bool, error)
}

// JournalStore appends and reads durable journal entries for a run.
type JournalStore interface {
	AppendJournalEntry(ctx context.Context, entry domain.JournalEntry) error
	ListJournalEntries(ctx context.Context, runID domain.RunID) ([]domain.JournalEntry, error)
}

// Claimer claims ready or lease-expired runs for a worker and manages leases.
type Claimer interface {
	ClaimRuns(ctx context.Context, workerID string, leaseTTL time.Duration, agentKeys []string, limit int) ([]domain.Run, error)
	HeartbeatLease(ctx context.Context, id domain.RunID, workerID string, fencingToken int64, leaseTTL time.Duration) error
	ReleaseLease(ctx context.Context, id domain.RunID, workerID string, fencingToken int64) error
}
