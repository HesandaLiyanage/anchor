package domain

import "errors"

var (
	// ErrNotFound indicates a requested entity does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalidTransition indicates a disallowed run status transition.
	ErrInvalidTransition = errors.New("invalid run status transition")
	// ErrFenced indicates a stale worker attempted a write with an outdated fencing token.
	ErrFenced = errors.New("fenced: stale fencing token")
	// ErrNonDeterminism indicates replay diverged from the recorded journal.
	ErrNonDeterminism = errors.New("non-deterministic replay detected")
	// ErrConflict indicates a uniqueness or state conflict.
	ErrConflict = errors.New("conflict")
	// ErrUnsafeRecovery indicates an unresolved intent on an Unsafe tool requires human intervention (D5).
	ErrUnsafeRecovery = errors.New("unsafe tool has unresolved intent; manual attention required")
	// ErrSignalTimeout indicates an AwaitSignal step timed out before the signal arrived.
	ErrSignalTimeout = errors.New("signal wait timed out")
)
