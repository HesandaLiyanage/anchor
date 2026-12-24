package chaos_test

import (
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/chaos"
)

func TestGenerateScheduleIsDeterministic(t *testing.T) {
	s1 := chaos.GenerateSchedule(42, 4, 200*time.Millisecond, 900*time.Millisecond, 10)
	s2 := chaos.GenerateSchedule(42, 4, 200*time.Millisecond, 900*time.Millisecond, 10)

	if len(s1.Events) != 10 || len(s2.Events) != 10 {
		t.Fatalf("expected 10 events, got %d and %d", len(s1.Events), len(s2.Events))
	}
	for i := range s1.Events {
		if s1.Events[i] != s2.Events[i] {
			t.Fatalf("event %d differed: %+v vs %+v", i, s1.Events[i], s2.Events[i])
		}
		if s1.Events[i].WorkerIndex < 0 || s1.Events[i].WorkerIndex >= 4 {
			t.Fatalf("worker index out of bounds: %d", s1.Events[i].WorkerIndex)
		}
	}
}
