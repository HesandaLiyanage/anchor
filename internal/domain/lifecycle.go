package domain

import "fmt"

// IsTerminal reports whether a RunStatus represents a finished run.
func (s RunStatus) IsTerminal() bool {
	switch s {
	case RunStatusCompleted, RunStatusFailed, RunStatusNeedsAttention:
		return true
	default:
		return false
	}
}

// CanTransition reports whether transitioning from `from` to `to` is valid.
func CanTransition(from, to RunStatus) bool {
	switch from {
	case RunStatusPending:
		return to == RunStatusRunning
	case RunStatusRunning:
		return to == RunStatusWaiting ||
			to == RunStatusCompleted ||
			to == RunStatusFailed ||
			to == RunStatusNeedsAttention ||
			to == RunStatusPending
	case RunStatusWaiting:
		return to == RunStatusPending || to == RunStatusRunning
	default:
		return false
	}
}

// ValidateTransition returns ErrInvalidTransition when `from -> to` is disallowed.
func ValidateTransition(from, to RunStatus) error {
	if !CanTransition(from, to) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, from, to)
	}
	return nil
}
