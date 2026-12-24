package effects

import "sync"

// Stats summarizes ground-truth external side effects observed by the effects service.
type Stats struct {
	TotalEffects     int `json:"total_effects"`
	UniqueEffects    int `json:"unique_effects"`
	DuplicateEffects int `json:"duplicate_effects"`
	FencedRejections int `json:"fenced_rejections"`
}

// Ledger records every applied side effect keyed by (run_id, step_name).
type Ledger struct {
	mu      sync.Mutex
	applied map[string]int
	stats   Stats
}

// NewLedger creates an empty ground-truth effects ledger.
func NewLedger() *Ledger {
	return &Ledger{
		applied: make(map[string]int),
	}
}

// RecordApplied records that an external side effect was executed for (runID, stepName).
func (l *Ledger) RecordApplied(runID, stepName string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	key := runID + ":" + stepName
	l.applied[key]++
	l.stats.TotalEffects++
	if l.applied[key] == 1 {
		l.stats.UniqueEffects++
	} else {
		l.stats.DuplicateEffects++
	}
}

// RecordFencedRejection increments the count of stale fencing token rejections.
func (l *Ledger) RecordFencedRejection() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stats.FencedRejections++
}

// Snapshot returns a copy of current ground-truth counters.
func (l *Ledger) Snapshot() Stats {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stats
}

// Reset clears all recorded ledger state.
func (l *Ledger) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.applied = make(map[string]int)
	l.stats = Stats{}
}
