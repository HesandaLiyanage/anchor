package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/engine"
)

func BenchmarkCanonicalJSON(b *testing.B) {
	payload := json.RawMessage(`{"team":"platform","environment":"prod","plan":{"provider":"aws","region":"us-east-1","instances":3,"instance_type":"c7g.large"}}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := engine.CanonicalJSON(payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRequestHash(b *testing.B) {
	payload := json.RawMessage(`{"provider":"aws","region":"us-east-1","instances":3,"instance_type":"c7g.large"}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := engine.RequestHash(domain.StepKindTool, "deploy", payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReplay(b *testing.B) {
	for _, numSteps := range []int{10, 100, 1000} {
		b.Run(fmt.Sprintf("steps=%d", numSteps), func(b *testing.B) {
			store := &memStore{runs: make(map[domain.RunID]domain.Run)}
			run := domain.Run{
				ID:           "run-bench-replay",
				AgentName:    "bench-agent",
				AgentVersion: "v1",
				Status:       domain.RunStatusRunning,
				Input:        json.RawMessage(`{}`),
				FencingToken: 1,
			}
			store.runs[run.ID] = run

			reg := engine.NewRegistry()
			reg.Register("bench-agent", "v1", func(ctx anchor.Context, _ json.RawMessage) (json.RawMessage, error) {
				for i := 0; i < numSteps; i++ {
					if _, err := ctx.ExecuteLLM(fmt.Sprintf("step-%d", i), "prompt"); err != nil {
						return nil, err
					}
				}
				return json.RawMessage(`{"ok":true}`), nil
			})

			exec := engine.NewExecutor(reg, store, store, stubLLM{}, stubTools{}, nil)
			// Warm run populates the journal with `numSteps` committed entries.
			if err := exec.Execute(context.Background(), run); err != nil {
				b.Fatalf("warm execute: %v", err)
			}

			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := exec.Execute(context.Background(), run); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
