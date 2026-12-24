package engine

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// RetryPolicy configures bounded exponential backoff with jitter for transient tool errors.
type RetryPolicy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

// DefaultRetryPolicy returns the standard retry policy for transient tool failures.
func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{
		MaxAttempts: 3,
		BaseDelay:   25 * time.Millisecond,
		MaxDelay:    500 * time.Millisecond,
	}
}

func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, domain.ErrFenced) ||
		errors.Is(err, domain.ErrNonDeterminism) ||
		errors.Is(err, domain.ErrUnsafeRecovery) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return true
}

func retryDelay(policy RetryPolicy, attempt int) time.Duration {
	delay := policy.BaseDelay << attempt
	if delay > policy.MaxDelay || delay <= 0 {
		delay = policy.MaxDelay
	}
	// Full jitter in [0.5*delay, 1.0*delay].
	half := delay / 2
	if half <= 0 {
		return delay
	}
	return half + time.Duration(rand.Int64N(int64(half))) //nolint:gosec // non-cryptographic retry jitter
}
