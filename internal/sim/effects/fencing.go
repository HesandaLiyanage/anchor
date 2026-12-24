package effects

import "sync"

// FenceGuard enforces monotonically non-decreasing fencing tokens per run_id (D6).
type FenceGuard struct {
	mu       sync.Mutex
	maxToken map[string]int64
}

// NewFenceGuard constructs an empty FenceGuard.
func NewFenceGuard() *FenceGuard {
	return &FenceGuard{
		maxToken: make(map[string]int64),
	}
}

// CheckAndAdvance rejects any token strictly less than the highest token seen for runID.
// Otherwise it advances maxToken[runID] = token and returns true.
func (g *FenceGuard) CheckAndAdvance(runID string, token int64) bool {
	if runID == "" || token <= 0 {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	if maxSeen, ok := g.maxToken[runID]; ok && token < maxSeen {
		return false
	}
	g.maxToken[runID] = token
	return true
}

// Reset clears all tracked fencing tokens.
func (g *FenceGuard) Reset() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.maxToken = make(map[string]int64)
}
