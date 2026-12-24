package fakellm

import "sync"

// Stats summarizes LLM invocations and token usage across all workers.
type Stats struct {
	TotalCalls    int `json:"total_calls"`
	TotalTokens   int `json:"total_tokens"`
	RespentCalls  int `json:"respent_calls"`
	RespentTokens int `json:"respent_tokens"`
}

// Ledger tracks per-(run_id, step_name) LLM calls to measure recovery token waste.
type Ledger struct {
	mu    sync.Mutex
	calls map[string]int
	stats Stats
}

// NewLedger creates an empty token accounting ledger.
func NewLedger() *Ledger {
	return &Ledger{
		calls: make(map[string]int),
	}
}

// Record logs one LLM invocation for (runID, stepName). Any call beyond the first
// for the same (runID, stepName) is counted as re-spent tokens.
func (l *Ledger) Record(runID, stepName string, promptTokens, completionTokens int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	tokens := promptTokens + completionTokens
	key := runID + ":" + stepName
	l.calls[key]++

	l.stats.TotalCalls++
	l.stats.TotalTokens += tokens
	if l.calls[key] > 1 {
		l.stats.RespentCalls++
		l.stats.RespentTokens += tokens
	}
}

// Snapshot returns a copy of current ledger counters.
func (l *Ledger) Snapshot() Stats {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stats
}

// Reset clears all recorded ledger state.
func (l *Ledger) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = make(map[string]int)
	l.stats = Stats{}
}
