package domain_test

import (
	"errors"
	"testing"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

func TestLifecycleTransitions(t *testing.T) {
	valid := [][2]domain.RunStatus{
		{domain.RunStatusPending, domain.RunStatusRunning},
		{domain.RunStatusRunning, domain.RunStatusCompleted},
		{domain.RunStatusRunning, domain.RunStatusFailed},
		{domain.RunStatusRunning, domain.RunStatusWaiting},
		{domain.RunStatusRunning, domain.RunStatusNeedsAttention},
		{domain.RunStatusWaiting, domain.RunStatusPending},
		{domain.RunStatusWaiting, domain.RunStatusRunning},
	}

	for _, pair := range valid {
		if err := domain.ValidateTransition(pair[0], pair[1]); err != nil {
			t.Errorf("expected %s -> %s to be valid, got %v", pair[0], pair[1], err)
		}
	}

	invalid := [][2]domain.RunStatus{
		{domain.RunStatusPending, domain.RunStatusCompleted},
		{domain.RunStatusCompleted, domain.RunStatusRunning},
		{domain.RunStatusFailed, domain.RunStatusPending},
		{domain.RunStatusNeedsAttention, domain.RunStatusRunning},
	}

	for _, pair := range invalid {
		err := domain.ValidateTransition(pair[0], pair[1])
		if !errors.Is(err, domain.ErrInvalidTransition) {
			t.Errorf("expected ErrInvalidTransition for %s -> %s, got %v", pair[0], pair[1], err)
		}
	}
}

func TestBuildIdempotencyKey(t *testing.T) {
	got := domain.BuildIdempotencyKey("run-123", 4, "deploy")
	want := "run-123:4:deploy"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
