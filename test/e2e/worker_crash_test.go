package e2e_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	apiv1 "github.com/HesandaLiyanage/anchor/api/v1"
)

type workerCrashFixture struct {
	AgentName    string          `json:"agent_name"`
	AgentVersion string          `json:"agent_version"`
	Input        json.RawMessage `json:"input"`
	EffectsDelay string          `json:"effects_delay"`
	LeaseTTL     string          `json:"lease_ttl"`
}

func TestWorkerCrashTakeoverCompletesRun(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "worker_crash.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx workerCrashFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	effectsDelay, err := time.ParseDuration(fx.EffectsDelay)
	if err != nil {
		t.Fatalf("parse effects_delay: %v", err)
	}

	h := StartHarnessWithOptions(t, HarnessOptions{
		WorkerCount:  0,
		EffectsDelay: effectsDelay,
	})

	worker1Env := append([]string{}, h.BaseEnv...)
	worker1Env = append(worker1Env,
		"ANCHOR_WORKER_ID=crash-worker-1",
		"ANCHOR_WORKER_LEASE_TTL="+fx.LeaseTTL,
	)
	w1 := exec.Command(filepath.Join(h.BinDir, "anchor-worker"))
	w1.Env = worker1Env
	if err := w1.Start(); err != nil {
		t.Fatalf("start worker 1: %v", err)
	}
	t.Cleanup(func() {
		if w1.Process != nil {
			_ = w1.Process.Kill()
			_, _ = w1.Process.Wait()
		}
	})

	ctx := context.Background()
	created, err := h.Client.CreateRun(ctx, apiv1.CreateRunRequest{
		AgentName:    fx.AgentName,
		AgentVersion: fx.AgentVersion,
		Input:        fx.Input,
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	// Wait until worker 1 has journaled at least step 1 ("plan") so replay skips LLM on takeover.
	claimDeadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(claimDeadline) {
		entries, err := h.Client.ListJournal(ctx, created.ID)
		if err == nil && len(entries) >= 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Kill worker 1 mid-run with SIGKILL.
	if err := w1.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatalf("SIGKILL worker 1: %v", err)
	}
	_, _ = w1.Process.Wait()

	// Start worker 2; it must take over after lease expiry and complete the run.
	worker2Env := append([]string{}, h.BaseEnv...)
	worker2Env = append(worker2Env,
		"ANCHOR_WORKER_ID=crash-worker-2",
		"ANCHOR_WORKER_LEASE_TTL="+fx.LeaseTTL,
	)
	startProcess(t, filepath.Join(h.BinDir, "anchor-worker"), worker2Env)

	var finalRun apiv1.RunView
	completeDeadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(completeDeadline) {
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
		t.Fatalf("expected run COMPLETED after worker crash takeover, got status=%s err=%q", finalRun.Status, finalRun.Error)
	}
	if finalRun.FencingToken < 2 {
		t.Fatalf("expected fencing_token >= 2 after takeover, got %d", finalRun.FencingToken)
	}

	llmStats := h.GetFakeLLMStats(t)
	if llmStats.RespentTokens != 0 || llmStats.TotalCalls != 1 {
		t.Fatalf("expected 0 re-spent LLM tokens after replay recovery, got %+v", llmStats)
	}
}
