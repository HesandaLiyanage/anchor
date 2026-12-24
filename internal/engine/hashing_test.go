package engine_test

import (
	"encoding/json"
	"testing"

	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/engine"
)

func TestRequestHashIsOrderInvariant(t *testing.T) {
	a := json.RawMessage(`{"b":2,"a":{"y":true,"x":"<tag>&"}}`)
	b := json.RawMessage(`{"a":{"x":"<tag>&","y":true},"b":2}`)

	ha, err := engine.RequestHash(domain.StepKindTool, "deploy", a)
	if err != nil {
		t.Fatalf("RequestHash a: %v", err)
	}
	hb, err := engine.RequestHash(domain.StepKindTool, "deploy", b)
	if err != nil {
		t.Fatalf("RequestHash b: %v", err)
	}
	if ha != hb {
		t.Fatalf("expected identical hashes for reordered JSON keys, got %s vs %s", ha, hb)
	}

	hc, err := engine.RequestHash(domain.StepKindTool, "price", a)
	if err != nil {
		t.Fatalf("RequestHash c: %v", err)
	}
	if ha == hc {
		t.Fatal("expected different hashes for different step names")
	}
}

func FuzzCanonicalJSON(f *testing.F) {
	f.Add([]byte(`{"b":1,"a":[true,null,"hello<>&"]}`))
	f.Add([]byte(`[1,2,{"z":"x","a":3}]`))
	f.Add([]byte(`"plain"`))

	f.Fuzz(func(t *testing.T, data []byte) {
		if !json.Valid(data) {
			return
		}
		c1, err := engine.CanonicalJSON(json.RawMessage(data))
		if err != nil {
			t.Fatalf("CanonicalJSON first pass failed: %v", err)
		}
		c2, err := engine.CanonicalJSON(json.RawMessage(c1))
		if err != nil {
			t.Fatalf("CanonicalJSON second pass failed: %v", err)
		}
		if string(c1) != string(c2) {
			t.Fatalf("CanonicalJSON not idempotent:\nfirst:  %s\nsecond: %s", c1, c2)
		}
	})
}
