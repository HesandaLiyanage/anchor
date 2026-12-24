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

type approvalSignalFixture struct {
	AgentName       string          `json:"agent_name"`
	AgentVersion    string          `json:"agent_version"`
	ApproveInput    json.RawMessage `json:"approve_input"`
	TimeoutInput    json.RawMessage `json:"timeout_input"`
	ApprovalPayload json.RawMessage `json:"approval_payload"`
}

func TestApprovalAfterWorkerCrashAndDuplicateSignal(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "approval_signal.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx approvalSignalFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	h := StartHarnessWithOptions(t, HarnessOptions{WorkerCount: 0})

	w1Env := append([]string{}, h.BaseEnv...)
	w1Env = append(w1Env, "ANCHOR_WORKER_ID=approval-w1")
	w1 := exec.Command(filepath.Join(h.BinDir, "anchor-worker"))
	w1.Env = w1Env
	if err := w1.Start(); err != nil {
		t.Fatalf("start w1: %v", err)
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
		Input:        fx.ApproveInput,
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	// Wait until run suspends in WAITING state (worker released).
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got, err := h.Client.GetRun(ctx, created.ID)
		if err != nil {
			t.Fatalf("GetRun: %v", err)
		}
		if got.Status == "WAITING" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	// Kill worker 1 while run is WAITING, then launch worker 2.
	_ = w1.Process.Signal(syscall.SIGKILL)
	_, _ = w1.Process.Wait()

	w2Env := append([]string{}, h.BaseEnv...)
	w2Env = append(w2Env, "ANCHOR_WORKER_ID=approval-w2")
	startProcess(t, filepath.Join(h.BinDir, "anchor-worker"), w2Env)

	// Deliver approval signal twice (duplicate POST must be a no-op, D9).
	if err := h.Client.DeliverSignal(ctx, created.ID, "approval", fx.ApprovalPayload); err != nil {
		t.Fatalf("DeliverSignal 1: %v", err)
	}
	if err := h.Client.DeliverSignal(ctx, created.ID, "approval", json.RawMessage(`{"approved":false}`)); err != nil {
		t.Fatalf("DeliverSignal 2 (dup): %v", err)
	}

	var finalRun apiv1.RunView
	doneDeadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(doneDeadline) {
		got, err := h.Client.GetRun(ctx, created.ID)
		if err != nil {
			t.Fatalf("GetRun: %v", err)
		}
		finalRun = got
		if got.Status == "COMPLETED" || got.Status == "FAILED" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}

	if finalRun.Status != "COMPLETED" {
		t.Fatalf("expected COMPLETED after approval, got status=%s err=%q", finalRun.Status, finalRun.Error)
	}

	// Verify 0 duplicates and 0 re-spent LLM tokens across suspend + crash + resume.
	llmStats := h.GetFakeLLMStats(t)
	if llmStats.TotalCalls != 1 || llmStats.RespentTokens != 0 {
		t.Fatalf("expected 1 LLM call and 0 re-spent tokens, got %+v", llmStats)
	}
	fxStats := h.GetEffectsStats(t)
	if fxStats.TotalEffects != 3 || fxStats.UniqueEffects != 3 || fxStats.DuplicateEffects != 0 {
		t.Fatalf("expected 3 unique effects (price+deploy+email) and 0 duplicates, got %+v", fxStats)
	}
}

func TestApprovalSignalTimeoutWakesViaDBTimer(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "approval_signal.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx approvalSignalFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	h := StartHarness(t, 1)
	ctx := context.Background()

	created, err := h.Client.CreateRun(ctx, apiv1.CreateRunRequest{
		AgentName:    fx.AgentName,
		AgentVersion: fx.AgentVersion,
		Input:        fx.TimeoutInput,
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	var finalRun apiv1.RunView
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got, err := h.Client.GetRun(ctx, created.ID)
		if err != nil {
			t.Fatalf("GetRun: %v", err)
		}
		finalRun = got
		if got.Status == "COMPLETED" || got.Status == "FAILED" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}

	if finalRun.Status != "COMPLETED" {
		t.Fatalf("expected COMPLETED on signal timeout, got status=%s err=%q", finalRun.Status, finalRun.Error)
	}

	// Only price ran (1 effect); deploy and email must NOT have run.
	fxStats := h.GetEffectsStats(t)
	if fxStats.TotalEffects != 1 || fxStats.DuplicateEffects != 0 {
		t.Fatalf("expected 1 effect (price only) on timeout, got %+v", fxStats)
	}
}
