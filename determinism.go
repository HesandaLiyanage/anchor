package anchor

import "time"

// Now returns the current UTC time as a journaled durable step so replays observe
// the exact timestamp recorded on the first execution (D10).
func Now(ctx Context, stepName string) (time.Time, error) {
	return ctx.ExecuteNow(stepName)
}

// Random returns a uniform float64 in [0.0, 1.0) as a journaled durable step so
// replays observe the exact value recorded on the first execution (D10).
func Random(ctx Context, stepName string) (float64, error) {
	return ctx.ExecuteRandom(stepName)
}
