package llmhttp_test

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/adapters/llmhttp"
	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/ports"
	"github.com/HesandaLiyanage/anchor/internal/sim/fakellm"
)

func TestLLMHTTPClientRoundTrip(t *testing.T) {
	fixturesPath := filepath.Join("..", "..", "..", "configs", "fakellm-fixtures.json")
	responder, err := fakellm.LoadResponder(fixturesPath)
	if err != nil {
		t.Fatalf("LoadResponder: %v", err)
	}
	srv := fakellm.NewServer(responder, fakellm.NewLedger())
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	client := llmhttp.NewClient(config.LLMConfig{
		BaseURL: ts.URL,
		Timeout: 5 * time.Second,
	})

	resp, err := client.Complete(context.Background(), ports.LLMRequest{
		RunID:    "run-1",
		StepName: "plan",
		Prompt:   "provision app",
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if len(resp.Output) == 0 || resp.PromptTokens == 0 {
		t.Fatalf("unexpected response: %+v", resp)
	}
}
