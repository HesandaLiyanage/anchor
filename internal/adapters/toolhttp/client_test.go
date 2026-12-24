package toolhttp_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/adapters/toolhttp"
	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/ports"
	"github.com/HesandaLiyanage/anchor/internal/sim/effects"
)

func TestToolHTTPClientRoundTrip(t *testing.T) {
	ledger := effects.NewLedger()
	srv := effects.NewServer(ledger)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	client := toolhttp.NewClient(config.ToolsConfig{
		BaseURL: ts.URL,
		Timeout: 5 * time.Second,
	})

	res, err := client.Invoke(context.Background(), ports.ToolCall{
		RunID:          "run-1",
		StepName:       "deploy",
		ToolName:       "terraform-deploy",
		Mode:           ports.ToolModeQueryable,
		IdempotencyKey: "run-1:3:deploy",
		FencingToken:   1,
		Input:          json.RawMessage(`{"instances":3}`),
	})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if len(res.Output) == 0 {
		t.Fatal("expected non-empty output")
	}

	stats := ledger.Snapshot()
	if stats.TotalEffects != 1 || stats.DuplicateEffects != 0 {
		t.Fatalf("unexpected ledger stats: %+v", stats)
	}

	queried, found, err := client.Query(context.Background(), "terraform-deploy", "run-1:3:deploy")
	if err != nil || !found || len(queried.Output) == 0 {
		t.Fatalf("expected Query to find applied effect, got found=%v err=%v", found, err)
	}

	_, missing, err := client.Query(context.Background(), "terraform-deploy", "run-1:99:missing")
	if err != nil || missing {
		t.Fatalf("expected Query for unknown key to return found=false, got found=%v err=%v", missing, err)
	}
}
