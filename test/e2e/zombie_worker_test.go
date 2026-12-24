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

type zombieWorkerFixture struct {
	AgentName    string          `json:"agent_name"`
	AgentVersion string          `json:"agent_version"`
	Input        json.RawMessage `json:"input"`
	EffectsDelay string          `json:"effects_delay"`
	LeaseTTL     string          `json:"lease_ttl"`
}

func TestZombieWorkerFencedEndToEnd(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "zombie_worker.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx zombieWorkerFixture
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

	w1Env := append([]string{}, h.BaseEnv...)
	w1Env = append(w1Env,
		"ANCHOR_WORKER_ID=zombie-worker-1",
		"ANCHOR_WORKER_LEASE_TTL="+fx.LeaseTTL,
	)
	w1 := exec.Command(filepath.Join(h.BinDir, "anchor-worker"))
	w1.Env = w1Env
	if err := w1.Start(); err != nil {
		t.Fatalf("start worker 1: %v", err)
	}
	t.Cleanup(func() {
		if w1.Process != nil {
			_ = w1.Process.Signal(syscall.SIGCONT)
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

	// Wait until worker 1 has journaled step 1 ("plan") and is executing step 2 ("price").
	waitDeadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(waitDeadline) {
		entries, err := h.Client.ListJournal(ctx, created.ID)
		if err == nil && len(entries) >= 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Freeze worker 1 with SIGSTOP (simulating a long GC pause / VM freeze).
	if err := w1.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatalf("SIGSTOP worker 1: %v", err)
	}

	// Launch worker 2; it must take over after lease expiry (token=2) and complete the run.
	w2Env := append([]string{}, h.BaseEnv...)
	w2Env = append(w2Env,
		"ANCHOR_WORKER_ID=zombie-worker-2",
		"ANCHOR_WORKER_LEASE_TTL="+fx.LeaseTTL,
	)
	startProcess(t, filepath.Join(h.BinDir, "anchor-worker"), w2Env)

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
		time.Sleep(40 * time.Millisecond)
	}

	if finalRun.Status != "COMPLETED" || finalRun.FencingToken < 2 {
		t.Fatalf("expected COMPLETED with fencing_token >= 2, got status=%s token=%d err=%q",
			finalRun.Status, finalRun.FencingToken, finalRun.Error)
	}

	// Snapshot effects before waking the zombie so we verify the zombie causes 0 new effects.
	fxBeforeWake := h.GetEffectsStats(t)

	// Wake the zombie worker (SIGCONT) and give it time to attempt stale tool/DB writes.
	if err := w1.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatalf("SIGCONT worker 1: %v", err)
	}
	time.Sleep(500 * time.Millisecond)

	// Zombie MUST NOT apply any side effect after waking up AND overall duplicates MUST be 0 (D1 + D5 + D6).
	fxAfterWake := h.GetEffectsStats(t)
	t.Logf("zombie E2E effects before_wake=%+v after_wake=%+v", fxBeforeWake, fxAfterWake)
	if fxAfterWake.TotalEffects != fxBeforeWake.TotalEffects {
		t.Fatalf("zombie worker applied %d stale effect(s) after wakeup: before=%+v after=%+v",
			fxAfterWake.TotalEffects-fxBeforeWake.TotalEffects, fxBeforeWake, fxAfterWake)
	}
	if fxAfterWake.DuplicateEffects != 0 {
		t.Fatalf("expected 0 duplicate effects under zombie freeze + S5 protocol, got %+v", fxAfterWake)
	}
}
