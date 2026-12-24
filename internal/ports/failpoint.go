package ports

// Failpoints injects deterministic failures at named protocol boundaries for testing.
// In normal production runs, NoopFailpoints is used.
type Failpoints interface {
	Hit(point string) error
}

// NoopFailpoints never fails.
type NoopFailpoints struct{}

// Hit always returns nil.
func (NoopFailpoints) Hit(string) error { return nil }
