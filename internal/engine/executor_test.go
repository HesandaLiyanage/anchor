package engine_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/examples/provision"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/engine"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

type memStore struct {
	runs    map[domain.RunID]domain.Run
	journal []domain.JournalEntry
}

func (m *memStore) CreateRun(_ context.Context, p ports.CreateRunParams) (domain.Run, error) {
	r := domain.Run{ID: p.ID, AgentName: p.AgentName, AgentVersion: p.AgentVersion, Status: domain.RunStatusPending, Input: p.Input}
	m.runs[p.ID] = r
	return r, nil
}

func (m *memStore) GetRun(_ context.Context, id domain.RunID) (domain.Run, error) {
	return m.runs[id], nil
}

func (m *memStore) CompleteRun(_ context.Context, id domain.RunID, _ int64, output json.RawMessage) error {
	r := m.runs[id]
	r.Status = domain.RunStatusCompleted
	r.Output = output
	m.runs[id] = r
	return nil
}

func (m *memStore) FailRun(_ context.Context, id domain.RunID, _ int64, errMsg string) error {
	r := m.runs[id]
	r.Status = domain.RunStatusFailed
	r.Error = errMsg
	m.runs[id] = r
	return nil
}

func (m *memStore) MarkNeedsAttention(_ context.Context, id domain.RunID, _ int64, reason string) error {
	r := m.runs[id]
	r.Status = domain.RunStatusNeedsAttention
	r.Error = reason
	m.runs[id] = r
	return nil
}

func (m *memStore) SuspendRun(_ context.Context, id domain.RunID, _ int64, _ *time.Time) error {
	r := m.runs[id]
	r.Status = domain.RunStatusWaiting
	m.runs[id] = r
	return nil
}

func (m *memStore) AppendJournalEntry(_ context.Context, entry domain.JournalEntry) error {
	m.journal = append(m.journal, entry)
	return nil
}

func (m *memStore) ListJournalEntries(_ context.Context, _ domain.RunID) ([]domain.JournalEntry, error) {
	return m.journal, nil
}

type stubLLM struct{}

func (stubLLM) Complete(_ context.Context, _ ports.LLMRequest) (ports.LLMResponse, error) {
	return ports.LLMResponse{
		Output:           json.RawMessage(`{"provider":"aws","region":"us-east-1","instances":3,"instance_type":"c7g.large"}`),
		PromptTokens:     100,
		CompletionTokens: 50,
	}, nil
}

type stubTools struct{}

func (stubTools) Invoke(_ context.Context, call ports.ToolCall) (ports.ToolResult, error) {
	out, _ := json.Marshal(provision.ToolResponse{
		Tool:           call.ToolName,
		IdempotencyKey: call.IdempotencyKey,
		Status:         "applied",
		Echo:           call.Input,
	})
	return ports.ToolResult{Output: out}, nil
}

func (stubTools) Query(_ context.Context, _, _ string) (ports.ToolResult, bool, error) {
	return ports.ToolResult{}, false, nil
}

func TestExecutorRunsProvisionAgentAndJournalsAllSteps(t *testing.T) {
	store := &memStore{runs: make(map[domain.RunID]domain.Run)}
	run := domain.Run{
		ID:           "run-unit-1",
		AgentName:    provision.AgentName,
		AgentVersion: provision.AgentVersion,
		Status:       domain.RunStatusRunning,
		Input:        json.RawMessage(`{"team":"infra","environment":"prod","owner_email":"ops@example.com"}`),
		FencingToken: 1,
	}
	store.runs[run.ID] = run

	reg := engine.NewRegistry()
	reg.Register(provision.AgentName, provision.AgentVersion, anchor.TypedAgent(provision.Agent))

	exec := engine.NewExecutor(reg, store, store, stubLLM{}, stubTools{}, nil)
	if err := exec.Execute(context.Background(), run); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	got := store.runs[run.ID]
	if got.Status != domain.RunStatusCompleted {
		t.Fatalf("expected COMPLETED, got %s (err=%s)", got.Status, got.Error)
	}
	var results []domain.JournalEntry
	for _, e := range store.journal {
		if e.Status == domain.EntryStatusResult {
			results = append(results, e)
		}
	}
	if len(results) != 4 {
		t.Fatalf("expected 4 result journal entries, got %d (total=%d)", len(results), len(store.journal))
	}
	wantSteps := []string{"plan", "price", "deploy", "email"}
	for i, want := range wantSteps {
		if results[i].StepName != want || results[i].Seq != i+1 {
			t.Fatalf("result %d: got seq=%d step=%q, want seq=%d step=%q", i, results[i].Seq, results[i].StepName, i+1, want)
		}
	}
}
