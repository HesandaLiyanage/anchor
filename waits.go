package anchor

import (
	"encoding/json"
	"fmt"
	"time"
)

// AwaitSignal suspends the run until a named signal arrives or timeout elapses,
// releasing the worker immediately while waiting (D4, D9).
func AwaitSignal[Out any](ctx Context, stepName, signalName string, timeout time.Duration) (Out, error) {
	var zero Out
	raw, err := ctx.ExecuteAwaitSignal(stepName, signalName, timeout)
	if err != nil {
		return zero, err
	}
	var out Out
	if err := json.Unmarshal(raw, &out); err != nil {
		return zero, fmt.Errorf("decode signal %q payload: %w", signalName, err)
	}
	return out, nil
}

// Sleep durably suspends the run for duration without holding a worker slot (D2, D4).
func Sleep(ctx Context, stepName string, duration time.Duration) error {
	return ctx.ExecuteSleep(stepName, duration)
}
