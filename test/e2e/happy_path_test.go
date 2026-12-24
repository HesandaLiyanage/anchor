package e2e_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	apiv1 "github.com/HesandaLiyanage/anchor/api/v1"
)

type happyPathFixture struct {
	AgentName                string          `json:"agent_name"`
	AgentVersion             string          `json:"agent_version"`
	Input                    json.RawMessage `json:"input"`
	ExpectedSteps            []string        `json:"expected_steps"`
	ExpectedLLMCalls         int             `json:"expected_llm_calls"`
	ExpectedRespentTokens    int             `json:"expected_respent_tokens"`
	ExpectedTotalEffects     int             `json:"expected_total_effects"`
	ExpectedUniqueEffects    int             `json:"expected_unique_effects"`
	ExpectedDuplicateEffects int             `json:"expected_duplicate_effects"`
}

func TestHappyPathEndToEnd(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "happy_path.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx happyPathFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	h := StartHarness(t, 1)
	ctx := context.Background()

	created, err := h.Client.CreateRun(ctx, apiv1.CreateRunRequest{
		AgentName:    fx.AgentName,
		AgentVersion: fx.AgentVersion,
		Input:        fx.Input,
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected non-empty run ID")
	}

	var finalRun apiv1.RunView
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		got, err := h.Client.GetRun(ctx, created.ID)
		if err != nil {
			t.Fatalf("GetRun: %v", err)
		}
		finalRun = got
		if got.Status == "COMPLETED" || got.Status == "FAILED" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	if finalRun.Status != "COMPLETED" {
		t.Fatalf("expected run COMPLETED, got status=%s err=%q", finalRun.Status, finalRun.Error)
	}

	entries, err := h.Client.ListJournal(ctx, created.ID)
	if err != nil {
		t.Fatalf("ListJournal: %v", err)
	}
	var results []apiv1.JournalEntryView
	for _, e := range entries {
		if e.Status == "result" {
			results = append(results, e)
		}
	}
	if len(results) != len(fx.ExpectedSteps) {
		t.Fatalf("expected %d result journal entries, got %d (total=%d)", len(fx.ExpectedSteps), len(results), len(entries))
	}
	for i, wantStep := range fx.ExpectedSteps {
		if results[i].Seq != i+1 || results[i].StepName != wantStep {
			t.Fatalf("journal[%d]: got seq=%d step=%q, want seq=%d step=%q",
				i, results[i].Seq, results[i].StepName, i+1, wantStep)
		}
	}

	llmStats := h.GetFakeLLMStats(t)
	if llmStats.TotalCalls != fx.ExpectedLLMCalls || llmStats.RespentTokens != fx.ExpectedRespentTokens {
		t.Fatalf("unexpected fakellm stats: %+v", llmStats)
	}

	fxStats := h.GetEffectsStats(t)
	if fxStats.TotalEffects != fx.ExpectedTotalEffects ||
		fxStats.UniqueEffects != fx.ExpectedUniqueEffects ||
		fxStats.DuplicateEffects != fx.ExpectedDuplicateEffects {
		t.Fatalf("unexpected effects stats: %+v", fxStats)
	}
}
