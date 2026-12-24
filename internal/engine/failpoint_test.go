package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/engine"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

type oneShotFailpoint struct {
	target string
	fired  bool
}

func (f *oneShotFailpoint) Hit(point string) error {
	if point == f.target && !f.fired {
		f.fired = true
		return context.Canceled
	}
	return nil
}

// realisticEffectTools simulates external service semantics:
//   - Idempotent tools deduplicate on IdempotencyKey without re-applying.
//   - Queryable and Unsafe tools DO duplicate if invoked twice; Queryable supports Query(key).
type realisticEffectTools struct {
	mu          sync.Mutex
	applied     map[string]ports.ToolResult
	effectCount int
	dupCount    int
}

func newRealisticEffectTools() *realisticEffectTools {
	return &realisticEffectTools{applied: make(map[string]ports.ToolResult)}
}

func (t *realisticEffectTools) Invoke(_ context.Context, call ports.ToolCall) (ports.ToolResult, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if call.Mode == ports.ToolModeIdempotent {
		if existing, ok := t.applied[call.IdempotencyKey]; ok {
			return existing, nil
		}
	}

	if _, already := t.applied[call.IdempotencyKey]; already {
		t.dupCount++
	}
	t.effectCount++
	res := ports.ToolResult{Output: json.RawMessage(`{"status":"applied"}`)}
	t.applied[call.IdempotencyKey] = res
	return res, nil
}

func (t *realisticEffectTools) Query(_ context.Context, _, idempotencyKey string) (ports.ToolResult, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	res, ok := t.applied[idempotencyKey]
	return res, ok, nil
}

// TestFailpointMatrix proves every cell of the D5 recovery table:
// 4 crash boundaries x 3 tool modes = 12 deterministic cases.
func TestFailpointMatrix(t *testing.T) {
	boundaries := []string{
		engine.FailpointBeforeIntent,
		engine.FailpointAfterIntentBeforeCall,
		engine.FailpointAfterCallBeforeResult,
		engine.FailpointAfterResult,
	}
	modes := []anchor.ToolMode{
		anchor.ToolQueryable,
		anchor.ToolIdempotent,
		anchor.ToolUnsafe,
	}

	for _, mode := range modes {
		for _, boundary := range boundaries {
			name := fmt.Sprintf("%s/%s", mode, boundary)
			t.Run(name, func(t *testing.T) {
				store := &memStore{runs: make(map[domain.RunID]domain.Run)}
				run := domain.Run{
					ID:           domain.RunID("run-fp-" + name),
					AgentName:    "fp-agent",
					AgentVersion: "v1",
					Status:       domain.RunStatusRunning,
					Input:        json.RawMessage(`{}`),
					FencingToken: 1,
				}
				store.runs[run.ID] = run

				tools := newRealisticEffectTools()
				fp := &oneShotFailpoint{target: boundary}

				reg := engine.NewRegistry()
				reg.Register("fp-agent", "v1", func(ctx anchor.Context, _ json.RawMessage) (json.RawMessage, error) {
					return ctx.ExecuteTool("action", "ext-tool", mode, json.RawMessage(`{"k":"v"}`))
				})

				exec := engine.NewExecutor(reg, store, store, &countingLLM{}, tools, nil).WithFailpoints(fp)

				// Attempt 1 crashes deterministically at `boundary`.
				if err := exec.Execute(context.Background(), run); err == nil {
					t.Fatalf("expected crash at failpoint %s", boundary)
				}

				// Attempt 2 recovers with token=2.
				run.FencingToken = 2
				if err := exec.Execute(context.Background(), run); err != nil {
					t.Fatalf("recovery Execute error: %v", err)
				}

				got := store.runs[run.ID]
				if tools.dupCount != 0 {
					t.Fatalf("expected 0 duplicates, got %d", tools.dupCount)
				}

				// Check exact D5 expectations:
				if mode == anchor.ToolUnsafe &&
					(boundary == engine.FailpointAfterIntentBeforeCall || boundary == engine.FailpointAfterCallBeforeResult) {
					if got.Status != domain.RunStatusNeedsAttention {
						t.Fatalf("expected NEEDS_ATTENTION for unsafe unresolved intent, got %s", got.Status)
					}
					wantEffects := 0
					if boundary == engine.FailpointAfterCallBeforeResult {
						wantEffects = 1
					}
					if tools.effectCount != wantEffects {
						t.Fatalf("expected %d effect(s), got %d", wantEffects, tools.effectCount)
					}
					return
				}

				if got.Status != domain.RunStatusCompleted {
					t.Fatalf("expected COMPLETED, got %s (err=%s)", got.Status, got.Error)
				}
				if tools.effectCount != 1 {
					t.Fatalf("expected exactly 1 applied effect, got %d", tools.effectCount)
				}
			})
		}
	}
}
