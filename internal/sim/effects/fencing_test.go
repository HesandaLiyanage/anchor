package effects_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	toolproto "github.com/HesandaLiyanage/anchor/api/toolproto/v1"
	"github.com/HesandaLiyanage/anchor/internal/sim/effects"
)

func TestEffectsResourceFencingRejectsStaleToken(t *testing.T) {
	ledger := effects.NewLedger()
	srv := effects.NewServer(ledger, effects.Options{EnforceFencing: true})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	call := func(token string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/tools/deploy", bytes.NewReader([]byte(`{}`)))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set(toolproto.HeaderRunID, "run-fence-res")
		req.Header.Set(toolproto.HeaderStepName, "deploy")
		req.Header.Set(toolproto.HeaderIdempotencyKey, "run-fence-res:3:deploy")
		req.Header.Set(toolproto.HeaderFencingToken, token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("do: %v", err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	if code := call("2"); code != http.StatusOK {
		t.Fatalf("expected 200 for token=2, got %d", code)
	}
	if code := call("1"); code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 for stale token=1, got %d", code)
	}

	stats := ledger.Snapshot()
	if stats.TotalEffects != 1 || stats.DuplicateEffects != 0 || stats.FencedRejections != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}
