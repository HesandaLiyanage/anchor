package effects_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	toolproto "github.com/HesandaLiyanage/anchor/api/toolproto/v1"
	"github.com/HesandaLiyanage/anchor/internal/sim/effects"
)

func TestEffectsLedgerCountsDuplicates(t *testing.T) {
	srv := effects.NewServer(effects.NewLedger())
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	invoke := func() {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/tools/deploy", bytes.NewReader([]byte(`{"instances":3}`)))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set(toolproto.HeaderRunID, "run-1")
		req.Header.Set(toolproto.HeaderStepName, "deploy")
		req.Header.Set(toolproto.HeaderIdempotencyKey, "run-1:3:deploy")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("do request: %v", err)
		}
		_ = resp.Body.Close()
	}

	invoke()
	invoke()

	statsResp, err := http.Get(ts.URL + "/stats")
	if err != nil {
		t.Fatalf("get stats: %v", err)
	}
	defer func() { _ = statsResp.Body.Close() }()

	var stats effects.Stats
	if err := json.NewDecoder(statsResp.Body).Decode(&stats); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	if stats.TotalEffects != 2 || stats.UniqueEffects != 1 || stats.DuplicateEffects != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}
