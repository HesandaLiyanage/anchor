package e2e_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestBaselineAblationComparison(t *testing.T) {
	modes := []string{"naive", "checkpoint", "anchor-unfenced", "anchor"}
	results := make(map[string]chaosReportView, len(modes))

	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			h := StartHarnessWithOptions(t, HarnessOptions{
				WorkerCount:      0,
				EffectsDelay:     60 * time.Millisecond,
				LostResponseRate: 0.15,
			})

			reportPath := filepath.Join(t.TempDir(), mode+".json")
			cmd := exec.Command(filepath.Join(h.BinDir, "anchor-chaos"),
				"-mode", mode,
				"-output", reportPath,
			)
			cmd.Env = append([]string{}, h.BaseEnv...)
			cmd.Env = append(cmd.Env,
				"ANCHOR_CHAOS_SEED=42",
				"ANCHOR_CHAOS_NUM_RUNS=30",
				"ANCHOR_CHAOS_WORKER_COUNT=3",
				"ANCHOR_WORKER_CONCURRENCY=4",
				"ANCHOR_WORKER_LEASE_TTL=500ms",
				"ANCHOR_CHAOS_KILL_INTERVAL=90ms",
				"ANCHOR_CHAOS_FREEZE_DURATION=800ms",
				"ANCHOR_CHAOS_DRAIN_TIMEOUT=10s",
				"ANCHOR_CHAOS_SERVER_URL="+h.ServerURL,
				"ANCHOR_CHAOS_FAKELLM_URL="+h.FakeLLMURL,
				"ANCHOR_CHAOS_EFFECTS_URL="+h.EffectsURL,
				"ANCHOR_CHAOS_WORKER_BIN="+filepath.Join(h.BinDir, "anchor-worker"),
				"ANCHOR_CHAOS_AGENT_NAME=provision",
				"ANCHOR_CHAOS_AGENT_VERSION=v1",
			)

			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("mode=%s anchor-chaos failed: %v\n%s", mode, err, string(out))
			}
			t.Logf("\n%s", string(out))

			raw, err := os.ReadFile(reportPath)
			if err != nil {
				t.Fatalf("read %s report: %v", mode, err)
			}
			var rep chaosReportView
			if err := json.Unmarshal(raw, &rep); err != nil {
				t.Fatalf("parse %s report: %v", mode, err)
			}
			results[mode] = rep
		})
	}

	if results["anchor"].RunsLost != 0 || results["anchor"].DuplicateEffects != 0 {
		t.Fatalf("anchor MUST have 0 lost runs and 0 duplicates, got %+v", results["anchor"])
	}
	if results["naive"].DuplicateEffects == 0 {
		t.Fatalf("naive baseline expected duplicates > 0 under chaos, got %+v", results["naive"])
	}
	if results["checkpoint"].DuplicateEffects == 0 {
		t.Fatalf("checkpoint baseline expected duplicates > 0 under lost-response + crash chaos, got %+v", results["checkpoint"])
	}

	t.Logf("Ablation summary: naive(dups=%d, respent=%d) checkpoint(dups=%d, respent=%d) anchor-unfenced(dups=%d, respent=%d) anchor(dups=%d, respent=%d)",
		results["naive"].DuplicateEffects, results["naive"].LLMRespentTokens,
		results["checkpoint"].DuplicateEffects, results["checkpoint"].LLMRespentTokens,
		results["anchor-unfenced"].DuplicateEffects, results["anchor-unfenced"].LLMRespentTokens,
		results["anchor"].DuplicateEffects, results["anchor"].LLMRespentTokens,
	)
}
