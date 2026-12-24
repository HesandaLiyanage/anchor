package anchor

import "errors"

var (
	// ErrNotFound indicates a requested run or resource was not found.
	ErrNotFound = errors.New("not found")
	// ErrFenced indicates execution lost ownership of the run to another worker.
	ErrFenced = errors.New("fenced")
	// ErrNonDeterminism indicates replay diverged from previously recorded journal steps.
	ErrNonDeterminism = errors.New("non-determinism")
	// ErrSignalTimeout indicates an AwaitSignal step timed out before the signal arrived.
	ErrSignalTimeout = errors.New("signal wait timed out")
)
