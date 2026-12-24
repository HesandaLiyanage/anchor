package fakellm_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/HesandaLiyanage/anchor/internal/sim/fakellm"
)

func TestFakeLLMTracksRespentTokens(t *testing.T) {
	fixturesPath := filepath.Join("..", "..", "..", "configs", "fakellm-fixtures.json")
	responder, err := fakellm.LoadResponder(fixturesPath)
	if err != nil {
		t.Fatalf("LoadResponder: %v", err)
	}
	srv := fakellm.NewServer(responder, fakellm.NewLedger())
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	body, _ := json.Marshal(fakellm.CompleteRequest{
		RunID:    "run-1",
		StepName: "plan",
		Prompt:   "create plan",
	})

	// First call: counted once, 0 re-spent.
	resp1, err := http.Post(ts.URL+"/v1/complete", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("post 1: %v", err)
	}
	_ = resp1.Body.Close()

	// Second call for same (run, step): counted as re-spent.
	resp2, err := http.Post(ts.URL+"/v1/complete", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("post 2: %v", err)
	}
	_ = resp2.Body.Close()

	statsResp, err := http.Get(ts.URL + "/stats")
	if err != nil {
		t.Fatalf("get stats: %v", err)
	}
	defer func() { _ = statsResp.Body.Close() }()

	var stats fakellm.Stats
	if err := json.NewDecoder(statsResp.Body).Decode(&stats); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	if stats.TotalCalls != 2 || stats.RespentCalls != 1 || stats.RespentTokens != 500 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}
