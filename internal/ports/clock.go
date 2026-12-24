package ports

import "time"

// Clock provides the current wall-clock time.
type Clock interface {
	Now() time.Time
}

// IDGen generates unique identifiers.
type IDGen interface {
	NewID() string
}
