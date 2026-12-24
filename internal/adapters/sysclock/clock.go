package sysclock

import (
	"time"

	"github.com/google/uuid"
)

// SystemClock implements ports.Clock using the system UTC clock.
type SystemClock struct{}

// Now returns the current UTC time.
func (SystemClock) Now() time.Time {
	return time.Now().UTC()
}

// UUIDGen implements ports.IDGen using RFC 4122 random UUIDs.
type UUIDGen struct{}

// NewID generates a new UUID string.
func (UUIDGen) NewID() string {
	return uuid.NewString()
}
