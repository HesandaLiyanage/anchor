package domain

import (
	"encoding/json"
	"time"
)

// Signal represents an external event or human approval delivered to a run.
type Signal struct {
	RunID     RunID
	Name      string
	Payload   json.RawMessage
	CreatedAt time.Time
}
