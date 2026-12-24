package chaos

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// Report summarizes the ground-truth outcome of a chaos run.
type Report struct {
	Mode                 string        `json:"mode"`
	Seed                 int64         `json:"seed"`
	RunsTotal            int           `json:"runs_total"`
	RunsCompleted        int           `json:"runs_completed"`
	RunsFailed           int           `json:"runs_failed"`
	RunsNeedsAttention   int           `json:"runs_needs_attention"`
	RunsLost             int           `json:"runs_lost"`
	RecoveredRuns        int           `json:"recovered_runs"`
	RecoveryP50Ms        float64       `json:"recovery_p50_ms"`
	RecoveryP99Ms        float64       `json:"recovery_p99_ms"`
	TotalEffects         int           `json:"total_effects"`
	UniqueEffects        int           `json:"unique_effects"`
	DuplicateEffects     int           `json:"duplicate_effects"`
	FencedRejections     int           `json:"fenced_rejections"`
	LLMCalls             int           `json:"llm_calls"`
	LLMTokensTotal       int           `json:"llm_tokens_total"`
	LLMRespentCalls      int           `json:"llm_respent_calls"`
	LLMRespentTokens     int           `json:"llm_respent_tokens"`
	FaultsInjected       int           `json:"faults_injected"`
	Duration             time.Duration `json:"duration"`
	ThroughputRunsPerSec float64       `json:"throughput_runs_per_sec"`
}

// FormatText returns a concise human-readable scoreboard table.
func (r Report) FormatText() string {
	return fmt.Sprintf(
		"=== Anchor Chaos Scoreboard (mode=%s, seed=%d, duration=%s, throughput=%.1f runs/s) ===\n"+
			"Runs:       total=%d completed=%d failed=%d needs_attention=%d lost=%d recovered=%d (p50=%.0fms p99=%.0fms)\n"+
			"Effects:    total=%d unique=%d duplicates=%d fenced_rejections=%d\n"+
			"LLM Tokens: calls=%d total=%d respent_calls=%d respent_tokens=%d\n"+
			"Faults:     injected=%d\n",
		r.Mode, r.Seed, r.Duration.Round(time.Millisecond), r.ThroughputRunsPerSec,
		r.RunsTotal, r.RunsCompleted, r.RunsFailed, r.RunsNeedsAttention, r.RunsLost, r.RecoveredRuns, r.RecoveryP50Ms, r.RecoveryP99Ms,
		r.TotalEffects, r.UniqueEffects, r.DuplicateEffects, r.FencedRejections,
		r.LLMCalls, r.LLMTokensTotal, r.LLMRespentCalls, r.LLMRespentTokens,
		r.FaultsInjected,
	)
}

// FormatMarkdownTable formats a slice of Reports as a Markdown comparison table.
func FormatMarkdownTable(reports []Report) string {
	var b strings.Builder
	b.WriteString("| Mode | Runs | Completed | Lost | Duplicate Effects | LLM Tokens Re-spent | Fenced Rejections | Recovered Runs | Recovery p50 | Recovery p99 | Throughput |\n")
	b.WriteString("|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, r := range reports {
		fmt.Fprintf(&b, "| `%s` | %d | %d | %d | %d | %d | %d | %d | %.0f ms | %.0f ms | %.1f runs/s |\n",
			r.Mode, r.RunsTotal, r.RunsCompleted, r.RunsLost, r.DuplicateEffects,
			r.LLMRespentTokens, r.FencedRejections, r.RecoveredRuns,
			r.RecoveryP50Ms, r.RecoveryP99Ms, r.ThroughputRunsPerSec,
		)
	}
	return b.String()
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

// WriteScheduleJSON persists the deterministic fault schedule to path.
func WriteScheduleJSON(path string, sched Schedule) error {
	raw, err := json.MarshalIndent(sched, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal schedule: %w", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("write schedule %q: %w", path, err)
	}
	return nil
}
