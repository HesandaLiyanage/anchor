package e2e_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

type chaosSmokeFixture struct {
	Seed              int64  `json:"seed"`
	NumRuns           int    `json:"num_runs"`
	WorkerCount       int    `json:"worker_count"`
	WorkerConcurrency int    `json:"worker_concurrency"`
	LeaseTTL          string `json:"lease_ttl"`
	KillInterval      string `json:"kill_interval"`
	FreezeDuration    string `json:"freeze_duration"`
	DrainTimeout      string  `json:"drain_timeout"`
	EffectsDelay      string  `json:"effects_delay"`
	LostResponseRate  float64 `json:"lost_response_rate"`
	AgentName         string  `json:"agent_name"`
	AgentVersion      string  `json:"agent_version"`
}

type chaosReportView struct {
	Seed               int64 `json:"seed"`
	RunsTotal          int   `json:"runs_total"`
	RunsCompleted      int   `json:"runs_completed"`
	RunsFailed         int   `json:"runs_failed"`
	RunsNeedsAttention int   `json:"runs_needs_attention"`
	RunsLost           int   `json:"runs_lost"`
	TotalEffects       int   `json:"total_effects"`
	UniqueEffects      int   `json:"unique_effects"`
	DuplicateEffects   int   `json:"duplicate_effects"`
	FencedRejections   int   `json:"fenced_rejections"`
	LLMRespentTokens   int   `json:"llm_respent_tokens"`
	FaultsInjected     int   `json:"faults_injected"`
}

func TestChaosSmokeRunsAndReports(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "chaos_smoke.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx chaosSmokeFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	effectsDelay, err := time.ParseDuration(fx.EffectsDelay)
	if err != nil {
		t.Fatalf("parse effects_delay: %v", err)
	}

	// Start stack with 0 pre-launched workers; anchor-chaos supervises its own workers.
	h := StartHarnessWithOptions(t, HarnessOptions{
		WorkerCount:      0,
		EffectsDelay:     effectsDelay,
		LostResponseRate: fx.LostResponseRate,
	})

	reportPath := filepath.Join(t.TempDir(), "report.json")
	cmd := exec.Command(filepath.Join(h.BinDir, "anchor-chaos"), "-output", reportPath)
	cmd.Env = append([]string{}, h.BaseEnv...)
	cmd.Env = append(cmd.Env,
		fmt.Sprintf("ANCHOR_CHAOS_SEED=%d", fx.Seed),
		fmt.Sprintf("ANCHOR_CHAOS_NUM_RUNS=%d", fx.NumRuns),
		fmt.Sprintf("ANCHOR_CHAOS_WORKER_COUNT=%d", fx.WorkerCount),
		fmt.Sprintf("ANCHOR_WORKER_CONCURRENCY=%d", fx.WorkerConcurrency),
		"ANCHOR_WORKER_LEASE_TTL="+fx.LeaseTTL,
		"ANCHOR_CHAOS_KILL_INTERVAL="+fx.KillInterval,
		"ANCHOR_CHAOS_FREEZE_DURATION="+fx.FreezeDuration,
		"ANCHOR_CHAOS_DRAIN_TIMEOUT="+fx.DrainTimeout,
		"ANCHOR_CHAOS_SERVER_URL="+h.ServerURL,
		"ANCHOR_CHAOS_FAKELLM_URL="+h.FakeLLMURL,
		"ANCHOR_CHAOS_EFFECTS_URL="+h.EffectsURL,
		"ANCHOR_CHAOS_WORKER_BIN="+filepath.Join(h.BinDir, "anchor-worker"),
		"ANCHOR_CHAOS_AGENT_NAME="+fx.AgentName,
		"ANCHOR_CHAOS_AGENT_VERSION="+fx.AgentVersion,
	)

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("anchor-chaos failed: %v\n%s", err, string(out))
	}
	t.Logf("\n%s", string(out))

	rawReport, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report.json: %v", err)
	}
	var rep chaosReportView
	if err := json.Unmarshal(rawReport, &rep); err != nil {
		t.Fatalf("parse report.json: %v", err)
	}

	if rep.RunsTotal != fx.NumRuns {
		t.Fatalf("expected runs_total=%d, got %d", fx.NumRuns, rep.RunsTotal)
	}
	if rep.FaultsInjected == 0 {
		t.Fatalf("expected faults_injected > 0, got 0")
	}
	if rep.RunsLost != 0 {
		t.Fatalf("expected 0 lost runs, got %d (%+v)", rep.RunsLost, rep)
	}
	if rep.DuplicateEffects != 0 {
		t.Fatalf("expected 0 duplicate side effects under S5 protocol, got %d (%+v)", rep.DuplicateEffects, rep)
	}
	if rep.RunsCompleted+rep.RunsFailed+rep.RunsNeedsAttention+rep.RunsLost != rep.RunsTotal {
		t.Fatalf("run counts do not sum to total: %+v", rep)
	}
}
