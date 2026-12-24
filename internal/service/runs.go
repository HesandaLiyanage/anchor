package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// StartRunInput holds the domain parameters for creating a new run.
type StartRunInput struct {
	AgentName      string
	AgentVersion   string
	IdempotencyKey string
	Input          json.RawMessage
}

// RunService implements application use cases for managing runs and journals.
type RunService struct {
	runs    ports.RunStore
	journal ports.JournalStore
	idGen   ports.IDGen
}

// NewRunService constructs a RunService backed by the given ports.
func NewRunService(runs ports.RunStore, journal ports.JournalStore, idGen ports.IDGen) *RunService {
	return &RunService{
		runs:    runs,
		journal: journal,
		idGen:   idGen,
	}
}

// StartRun validates input, assigns a run ID, and enqueues a new PENDING run.
func (s *RunService) StartRun(ctx context.Context, in StartRunInput) (domain.Run, error) {
	if in.AgentName == "" {
		return domain.Run{}, errors.New("agent_name is required")
	}
	version := in.AgentVersion
	if version == "" {
		version = "v1"
	}
	rawInput := in.Input
	if len(rawInput) == 0 {
		rawInput = json.RawMessage(`{}`)
	}

	run, err := s.runs.CreateRun(ctx, ports.CreateRunParams{
		ID:             domain.RunID(s.idGen.NewID()),
		AgentName:      in.AgentName,
		AgentVersion:   version,
		IdempotencyKey: in.IdempotencyKey,
		Input:          rawInput,
	})
	if err != nil {
		return domain.Run{}, fmt.Errorf("start run: %w", err)
	}
	return run, nil
}

// GetRun returns the current state of a run.
func (s *RunService) GetRun(ctx context.Context, id domain.RunID) (domain.Run, error) {
	return s.runs.GetRun(ctx, id)
}

// ListJournal returns all journal entries for a run in sequence order.
func (s *RunService) ListJournal(ctx context.Context, id domain.RunID) ([]domain.JournalEntry, error) {
	if _, err := s.runs.GetRun(ctx, id); err != nil {
		return nil, err
	}
	return s.journal.ListJournalEntries(ctx, id)
}

// ListJournalPage returns a cursor-paginated slice of journal entries starting after afterSeq.
func (s *RunService) ListJournalPage(ctx context.Context, id domain.RunID, afterSeq, limit int) ([]domain.JournalEntry, int, error) {
	entries, err := s.ListJournal(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	filtered := make([]domain.JournalEntry, 0, len(entries))
	for _, e := range entries {
		if e.Seq > afterSeq {
			filtered = append(filtered, e)
		}
	}
	if limit <= 0 || len(filtered) <= limit {
		return filtered, 0, nil
	}
	page := filtered[:limit]
	nextCursor := page[len(page)-1].Seq
	return page, nextCursor, nil
}
