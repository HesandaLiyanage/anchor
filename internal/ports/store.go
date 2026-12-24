package ports

import (
	"context"
	"encoding/json"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// CreateRunParams carries inputs required to enqueue a new run.
type CreateRunParams struct {
	ID           domain.RunID
	AgentName    string
	AgentVersion string
	Input        json.RawMessage
}

// RunStore persists and retrieves runs.
type RunStore interface {
	CreateRun(ctx context.Context, params CreateRunParams) (domain.Run, error)
	GetRun(ctx context.Context, id domain.RunID) (domain.Run, error)
	CompleteRun(ctx context.Context, id domain.RunID, fencingToken int64, output json.RawMessage) error
	FailRun(ctx context.Context, id domain.RunID, fencingToken int64, errMsg string) error
}

// JournalStore appends and reads durable journal entries for a run.
type JournalStore interface {
	AppendJournalEntry(ctx context.Context, entry domain.JournalEntry) error
	ListJournalEntries(ctx context.Context, runID domain.RunID) ([]domain.JournalEntry, error)
}

// Claimer claims ready runs for a worker.
type Claimer interface {
	ClaimRuns(ctx context.Context, workerID string, limit int) ([]domain.Run, error)
}
