package chaos

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// Report summarizes the ground-truth outcome of a chaos run.
type Report struct {
	Seed               int64         `json:"seed"`
	RunsTotal          int           `json:"runs_total"`
	RunsCompleted      int           `json:"runs_completed"`
	RunsFailed         int           `json:"runs_failed"`
	RunsNeedsAttention int           `json:"runs_needs_attention"`
	RunsLost           int           `json:"runs_lost"`
	TotalEffects       int           `json:"total_effects"`
	UniqueEffects      int           `json:"unique_effects"`
	DuplicateEffects   int           `json:"duplicate_effects"`
	FencedRejections   int           `json:"fenced_rejections"`
	LLMCalls           int           `json:"llm_calls"`
	LLMTokensTotal     int           `json:"llm_tokens_total"`
	LLMRespentCalls    int           `json:"llm_respent_calls"`
	LLMRespentTokens   int           `json:"llm_respent_tokens"`
	FaultsInjected     int           `json:"faults_injected"`
	Duration           time.Duration `json:"duration"`
}

// FormatText returns a concise human-readable scoreboard table.
func (r Report) FormatText() string {
	return fmt.Sprintf(
		"=== Anchor Chaos Scoreboard (seed=%d, duration=%s) ===\n"+
			"Runs:       total=%d completed=%d failed=%d needs_attention=%d lost=%d\n"+
			"Effects:    total=%d unique=%d duplicates=%d fenced_rejections=%d\n"+
			"LLM Tokens: calls=%d total=%d respent_calls=%d respent_tokens=%d\n"+
			"Faults:     injected=%d\n",
		r.Seed, r.Duration.Round(time.Millisecond),
		r.RunsTotal, r.RunsCompleted, r.RunsFailed, r.RunsNeedsAttention, r.RunsLost,
		r.TotalEffects, r.UniqueEffects, r.DuplicateEffects, r.FencedRejections,
		r.LLMCalls, r.LLMTokensTotal, r.LLMRespentCalls, r.LLMRespentTokens,
		r.FaultsInjected,
	)
}

// WriteJSON persists the report as indented JSON to path.
func (r Report) WriteJSON(path string) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal report: %w", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("write report %q: %w", path, err)
	}
	return nil
}
