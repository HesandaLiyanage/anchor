package e2e_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/HesandaLiyanage/anchor/api/v1"
	"github.com/HesandaLiyanage/anchor/client"
)

func TestProductionHardeningAuthIdempotencyPaginationMetrics(t *testing.T) {
	const secret = "e2e-test-bearer-token"

	h := StartHarnessWithOptions(t, HarnessOptions{
		WorkerCount: 1,
		AuthToken:   secret,
	})
	ctx := context.Background()

	// 1. Unauthenticated client MUST be rejected (401).
	unauthClient := client.New(h.ServerURL, 5*time.Second)
	_, err := unauthClient.CreateRun(ctx, apiv1.CreateRunRequest{
		AgentName: "provision",
		Input:     json.RawMessage(`{"team":"sec","environment":"prod","owner_email":"sec@example.com"}`),
	})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 unauthorized error without bearer token, got %v", err)
	}

	// 2. Authenticated client with Idempotency-Key returns the exact same run ID on duplicate POST.
	authClient := client.New(h.ServerURL, 10*time.Second).WithBearerToken(secret)
	req := apiv1.CreateRunRequest{
		AgentName:    "provision",
		AgentVersion: "v1",
		Input:        json.RawMessage(`{"team":"sec","environment":"prod","owner_email":"sec@example.com"}`),
	}

	r1, err := authClient.CreateRunWithIdempotencyKey(ctx, "idem-create-1", req)
	if err != nil {
		t.Fatalf("CreateRun 1: %v", err)
	}
	r2, err := authClient.CreateRunWithIdempotencyKey(ctx, "idem-create-1", req)
	if err != nil {
		t.Fatalf("CreateRun 2 (idempotent): %v", err)
	}
	if r1.ID != r2.ID {
		t.Fatalf("expected identical run ID for same Idempotency-Key, got %s vs %s", r1.ID, r2.ID)
	}

	// Wait for completion so journal is populated.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got, err := authClient.GetRun(ctx, r1.ID)
		if err != nil {
			t.Fatalf("GetRun: %v", err)
		}
		if got.Status == "COMPLETED" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}

	// 3. Cursor pagination on GET /v1/runs/{id}/journal.
	page1, err := authClient.ListJournalPage(ctx, r1.ID, 0, 2)
	if err != nil {
		t.Fatalf("ListJournalPage 1: %v", err)
	}
	if len(page1.Entries) != 2 || page1.NextCursor == 0 {
		t.Fatalf("expected 2 entries and next_cursor > 0, got len=%d next=%d", len(page1.Entries), page1.NextCursor)
	}
	page2, err := authClient.ListJournalPage(ctx, r1.ID, page1.NextCursor, 10)
	if err != nil {
		t.Fatalf("ListJournalPage 2: %v", err)
	}
	if len(page2.Entries) == 0 {
		t.Fatal("expected remaining journal entries on page 2")
	}

	// 4. /readyz and /metrics operational endpoints.
	readyResp, err := http.Get(h.ServerURL + "/readyz") //nolint:gosec // local test harness URL
	if err != nil {
		t.Fatalf("GET /readyz: %v", err)
	}
	_ = readyResp.Body.Close()
	if readyResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /readyz, got %d", readyResp.StatusCode)
	}

	metricsResp, err := http.Get(h.ServerURL + "/metrics") //nolint:gosec // local test harness URL
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	metricsBody, _ := io.ReadAll(metricsResp.Body)
	_ = metricsResp.Body.Close()
	if metricsResp.StatusCode != http.StatusOK || !strings.Contains(string(metricsBody), "anchor_http_requests_total") {
		t.Fatalf("expected Prometheus metrics with anchor_http_requests_total, got status=%d", metricsResp.StatusCode)
	}
}
