package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/examples/provision"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/engine"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

type countingLLM struct {
	calls atomic.Int64
}

func (c *countingLLM) Complete(_ context.Context, _ ports.LLMRequest) (ports.LLMResponse, error) {
	c.calls.Add(1)
	return ports.LLMResponse{
		Output:           json.RawMessage(`{"provider":"aws","region":"us-east-1","instances":3,"instance_type":"c7g.large"}`),
		PromptTokens:     100,
		CompletionTokens: 50,
	}, nil
}

type countingTools struct {
	calls        atomic.Int64
	failOnCallNo int64
}

func (c *countingTools) Invoke(_ context.Context, call ports.ToolCall) (ports.ToolResult, error) {
	n := c.calls.Add(1)
	if c.failOnCallNo > 0 && n == c.failOnCallNo {
		return ports.ToolResult{}, context.Canceled
	}
	out, _ := json.Marshal(provision.ToolResponse{
		Tool:           call.ToolName,
		IdempotencyKey: call.IdempotencyKey,
		Status:         "applied",
		Echo:           call.Input,
	})
	return ports.ToolResult{Output: out}, nil
}

func (c *countingTools) Query(_ context.Context, _, _ string) (ports.ToolResult, bool, error) {
	return ports.ToolResult{}, false, nil
}

func TestReplaySkipsCompletedStepsWithZeroReexecution(t *testing.T) {
	for _, crashOnToolCall := range []int64{1, 2, 3} {
		store := &memStore{runs: make(map[domain.RunID]domain.Run)}
		run := domain.Run{
			ID:           "run-replay-test",
			AgentName:    provision.AgentName,
			AgentVersion: provision.AgentVersion,
			Status:       domain.RunStatusRunning,
			Input:        json.RawMessage(`{"team":"infra","environment":"prod","owner_email":"ops@example.com"}`),
			FencingToken: 1,
		}
		store.runs[run.ID] = run

		llm := &countingLLM{}
		tools := &countingTools{failOnCallNo: crashOnToolCall}

		reg := engine.NewRegistry()
		reg.Register(provision.AgentName, provision.AgentVersion, anchor.TypedAgent(provision.Agent))

		exec := engine.NewExecutor(reg, store, store, llm, tools, nil)

		// First attempt crashes mid-run (context.Canceled).
		err := exec.Execute(context.Background(), run)
		if err == nil {
			t.Fatalf("crashOnToolCall=%d: expected error on simulated crash", crashOnToolCall)
		}

		// Second attempt replays journal and completes without re-executing finished steps.
		tools.failOnCallNo = 0
		run.FencingToken = 2
		if err := exec.Execute(context.Background(), run); err != nil {
			t.Fatalf("crashOnToolCall=%d: replay Execute error: %v", crashOnToolCall, err)
		}

		if store.runs[run.ID].Status != domain.RunStatusCompleted {
			t.Fatalf("crashOnToolCall=%d: expected COMPLETED, got %s", crashOnToolCall, store.runs[run.ID].Status)
		}
		if llm.calls.Load() != 1 {
			t.Fatalf("crashOnToolCall=%d: expected LLM called exactly once, got %d", crashOnToolCall, llm.calls.Load())
		}
		// Tool calls: failed call + 3 successful calls total; completed steps were NOT re-run.
		if tools.calls.Load() != 4 {
			t.Fatalf("crashOnToolCall=%d: expected 4 total tool invocations (1 failed + 3 succeeded), got %d", crashOnToolCall, tools.calls.Load())
		}
	}
}

func TestNonDeterminismMarksNeedsAttention(t *testing.T) {
	store := &memStore{runs: make(map[domain.RunID]domain.Run)}
	run := domain.Run{
		ID:           "run-nondet-1",
		AgentName:    "mutating",
		AgentVersion: "v1",
		Status:       domain.RunStatusRunning,
		Input:        json.RawMessage(`{}`),
		FencingToken: 1,
	}
	store.runs[run.ID] = run

	var attempt atomic.Int32
	reg := engine.NewRegistry()
	reg.Register("mutating", "v1", func(ctx anchor.Context, _ json.RawMessage) (json.RawMessage, error) {
		n := attempt.Add(1)
		prompt := "prompt-v1"
		if n > 1 {
			prompt = "prompt-v2-changed"
		}
		if _, err := ctx.ExecuteLLM("plan", prompt); err != nil {
			return nil, err
		}
		return nil, errors.New("abort after step 1")
	})

	exec := engine.NewExecutor(reg, store, store, &countingLLM{}, &countingTools{}, nil)
	_ = exec.Execute(context.Background(), run)

	// Replay with changed prompt -> must transition to NEEDS_ATTENTION.
	run.FencingToken = 2
	if err := exec.Execute(context.Background(), run); err != nil {
		t.Fatalf("replay returned unexpected error: %v", err)
	}
	got := store.runs[run.ID]
	if got.Status != domain.RunStatusNeedsAttention {
		t.Fatalf("expected NEEDS_ATTENTION on non-deterministic replay, got %s (err=%s)", got.Status, got.Error)
	}
}

func TestNowAndRandomAreDeterministicAcrossReplays(t *testing.T) {
	store := &memStore{runs: make(map[domain.RunID]domain.Run)}
	run := domain.Run{
		ID:           "run-det-helpers",
		AgentName:    "det",
		AgentVersion: "v1",
		Status:       domain.RunStatusRunning,
		Input:        json.RawMessage(`{}`),
		FencingToken: 1,
	}
	store.runs[run.ID] = run

	type snap struct {
		Now time.Time `json:"now"`
		Rnd float64   `json:"rnd"`
	}
	var observed []snap
	var shouldAbort atomic.Bool
	shouldAbort.Store(true)

	reg := engine.NewRegistry()
	reg.Register("det", "v1", func(ctx anchor.Context, _ json.RawMessage) (json.RawMessage, error) {
		ts, err := anchor.Now(ctx, "clock")
		if err != nil {
			return nil, err
		}
		r, err := anchor.Random(ctx, "coin")
		if err != nil {
			return nil, err
		}
		observed = append(observed, snap{Now: ts, Rnd: r})
		if shouldAbort.Swap(false) {
			return nil, context.Canceled
		}
		return json.Marshal(snap{Now: ts, Rnd: r})
	})

	exec := engine.NewExecutor(reg, store, store, &countingLLM{}, &countingTools{}, nil)
	_ = exec.Execute(context.Background(), run)
	time.Sleep(5 * time.Millisecond)

	run.FencingToken = 2
	if err := exec.Execute(context.Background(), run); err != nil {
		t.Fatalf("replay Execute: %v", err)
	}
	if len(observed) != 2 {
		t.Fatalf("expected 2 observations, got %d", len(observed))
	}
	if !observed[0].Now.Equal(observed[1].Now) || observed[0].Rnd != observed[1].Rnd {
		t.Fatalf("expected identical Now/Random on replay, got %+v vs %+v", observed[0], observed[1])
	}
}
