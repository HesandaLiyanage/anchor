package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/engine"
)

type memSignals struct {
	mu   sync.Mutex
	sigs map[string]domain.Signal
}

func newMemSignals() *memSignals {
	return &memSignals{sigs: make(map[string]domain.Signal)}
}

func (m *memSignals) DeliverSignal(_ context.Context, runID domain.RunID, name string, payload json.RawMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := string(runID) + ":" + name
	if _, exists := m.sigs[k]; !exists {
		m.sigs[k] = domain.Signal{RunID: runID, Name: name, Payload: payload}
	}
	return nil
}

func (m *memSignals) GetSignal(_ context.Context, runID domain.RunID, name string) (domain.Signal, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sigs[string(runID)+":"+name]
	return s, ok, nil
}

func TestAwaitSignalSuspendsThenResumes(t *testing.T) {
	store := &memStore{runs: make(map[domain.RunID]domain.Run)}
	sigs := newMemSignals()
	llm := &countingLLM{}

	run := domain.Run{
		ID:           "run-await-1",
		AgentName:    "approval-agent",
		AgentVersion: "v1",
		Status:       domain.RunStatusRunning,
		Input:        json.RawMessage(`{}`),
		FencingToken: 1,
	}
	store.runs[run.ID] = run

	type approval struct {
		Approved bool `json:"approved"`
	}

	reg := engine.NewRegistry()
	reg.Register("approval-agent", "v1", func(ctx anchor.Context, _ json.RawMessage) (json.RawMessage, error) {
		if _, err := ctx.ExecuteLLM("plan", "make plan"); err != nil {
			return nil, err
		}
		ap, err := anchor.AwaitSignal[approval](ctx, "wait-approval", "approval", time.Hour)
		if err != nil {
			return nil, err
		}
		return json.Marshal(ap)
	})

	exec := engine.NewExecutor(reg, store, store, llm, stubTools{}, nil).WithSignals(sigs)

	// Attempt 1: runs LLM, hits AwaitSignal -> suspends (WAITING).
	if err := exec.Execute(context.Background(), run); err != nil {
		t.Fatalf("Execute 1: %v", err)
	}
	if store.runs[run.ID].Status != domain.RunStatusWaiting {
		t.Fatalf("expected WAITING, got %s", store.runs[run.ID].Status)
	}

	// Deliver signal and replay with token=2.
	_ = sigs.DeliverSignal(context.Background(), run.ID, "approval", json.RawMessage(`{"approved":true}`))
	run.FencingToken = 2
	if err := exec.Execute(context.Background(), run); err != nil {
		t.Fatalf("Execute 2: %v", err)
	}
	if store.runs[run.ID].Status != domain.RunStatusCompleted {
		t.Fatalf("expected COMPLETED after signal, got %s (err=%s)", store.runs[run.ID].Status, store.runs[run.ID].Error)
	}
	if llm.calls.Load() != 1 {
		t.Fatalf("expected 1 LLM call across suspend/resume, got %d", llm.calls.Load())
	}
}

func TestAwaitSignalTimeoutAndSleep(t *testing.T) {
	store := &memStore{runs: make(map[domain.RunID]domain.Run)}
	sigs := newMemSignals()

	run := domain.Run{
		ID:           "run-timeout-1",
		AgentName:    "timeout-agent",
		AgentVersion: "v1",
		Status:       domain.RunStatusRunning,
		Input:        json.RawMessage(`{}`),
		FencingToken: 1,
	}
	store.runs[run.ID] = run

	reg := engine.NewRegistry()
	reg.Register("timeout-agent", "v1", func(ctx anchor.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := anchor.Sleep(ctx, "nap", 40*time.Millisecond); err != nil {
			return nil, err
		}
		_, err := anchor.AwaitSignal[map[string]any](ctx, "wait", "approval", 40*time.Millisecond)
		if errors.Is(err, anchor.ErrSignalTimeout) {
			return json.RawMessage(`{"timed_out":true}`), nil
		}
		return nil, err
	})

	exec := engine.NewExecutor(reg, store, store, &countingLLM{}, stubTools{}, nil).WithSignals(sigs)

	// 1. Suspends on Sleep.
	if err := exec.Execute(context.Background(), run); err != nil {
		t.Fatalf("Execute 1: %v", err)
	}
	if store.runs[run.ID].Status != domain.RunStatusWaiting {
		t.Fatalf("expected WAITING on Sleep, got %s", store.runs[run.ID].Status)
	}
	time.Sleep(60 * time.Millisecond)

	// 2. Sleep finishes, suspends on AwaitSignal.
	run.FencingToken = 2
	if err := exec.Execute(context.Background(), run); err != nil {
		t.Fatalf("Execute 2: %v", err)
	}
	if store.runs[run.ID].Status != domain.RunStatusWaiting {
		t.Fatalf("expected WAITING on AwaitSignal, got %s", store.runs[run.ID].Status)
	}
	time.Sleep(60 * time.Millisecond)

	// 3. AwaitSignal times out cleanly -> COMPLETED with timed_out=true.
	run.FencingToken = 3
	if err := exec.Execute(context.Background(), run); err != nil {
		t.Fatalf("Execute 3: %v", err)
	}
	if store.runs[run.ID].Status != domain.RunStatusCompleted {
		t.Fatalf("expected COMPLETED after timeout handling, got %s (err=%s)", store.runs[run.ID].Status, store.runs[run.ID].Error)
	}
}

func TestUserPanicCapturedAsFailed(t *testing.T) {
	store := &memStore{runs: make(map[domain.RunID]domain.Run)}
	run := domain.Run{
		ID:           "run-panic-1",
		AgentName:    "panicky",
		AgentVersion: "v1",
		Status:       domain.RunStatusRunning,
		Input:        json.RawMessage(`{}`),
		FencingToken: 1,
	}
	store.runs[run.ID] = run

	reg := engine.NewRegistry()
	reg.Register("panicky", "v1", func(_ anchor.Context, _ json.RawMessage) (json.RawMessage, error) {
		panic("unexpected nil dereference")
	})

	exec := engine.NewExecutor(reg, store, store, &countingLLM{}, stubTools{}, nil)
	if err := exec.Execute(context.Background(), run); err != nil {
		t.Fatalf("Execute should handle panic cleanly, got err=%v", err)
	}
	if store.runs[run.ID].Status != domain.RunStatusFailed {
		t.Fatalf("expected FAILED on user panic, got %s", store.runs[run.ID].Status)
	}
}
