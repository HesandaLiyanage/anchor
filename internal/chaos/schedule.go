package chaos

import (
	"math/rand/v2"
	"time"
)

// FaultKind identifies a fault injected by the chaos supervisor.
type FaultKind string

const (
	FaultKill   FaultKind = "SIGKILL"
	FaultFreeze FaultKind = "SIGSTOP_CONT"
)

// FaultEvent describes a single scheduled fault targeting a worker slot.
type FaultEvent struct {
	Seq            int           `json:"seq"`
	Delay          time.Duration `json:"delay"`
	WorkerIndex    int           `json:"worker_index"`
	Kind           FaultKind     `json:"kind"`
	FreezeDuration time.Duration `json:"freeze_duration,omitempty"`
}

// Schedule is a deterministic sequence of faults generated from a seed.
type Schedule struct {
	Seed   int64        `json:"seed"`
	Events []FaultEvent `json:"events"`
}

// GenerateSchedule creates a reproducible fault schedule from seed, workerCount,
// base killInterval, freezeDuration (0 disables freezes), and maxEvents.
func GenerateSchedule(seed int64, workerCount int, killInterval, freezeDuration time.Duration, maxEvents int) Schedule {
	if workerCount <= 0 || killInterval <= 0 || maxEvents <= 0 {
		return Schedule{Seed: seed}
	}

	rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15)) //nolint:gosec // deterministic seeded chaos schedule
	events := make([]FaultEvent, 0, maxEvents)
	for i := 0; i < maxEvents; i++ {
		jitterFactor := 0.5 + rng.Float64()
		delay := time.Duration(float64(killInterval) * jitterFactor)

		kind := FaultKill
		var fDur time.Duration
		if freezeDuration > 0 && rng.Float64() < 0.4 {
			kind = FaultFreeze
			fDur = freezeDuration
		}

		events = append(events, FaultEvent{
			Seq:            i + 1,
			Delay:          delay,
			WorkerIndex:    rng.IntN(workerCount),
			Kind:           kind,
			FreezeDuration: fDur,
		})
	}
	return Schedule{
		Seed:   seed,
		Events: events,
	}
}
