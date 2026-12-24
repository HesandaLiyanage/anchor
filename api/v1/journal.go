package v1

import (
	"encoding/json"
	"time"
)

// JournalEntryView is the public wire representation of a journal step entry.
type JournalEntryView struct {
	RunID          string          `json:"run_id"`
	Seq            int             `json:"seq"`
	StepName       string          `json:"step_name"`
	Kind           string          `json:"kind"`
	Status         string          `json:"status"`
	RequestHash    string          `json:"request_hash,omitempty"`
	IdempotencyKey string          `json:"idempotency_key,omitempty"`
	Payload        json.RawMessage `json:"payload"`
	FencingToken   int64           `json:"fencing_token"`
	CreatedAt      time.Time       `json:"created_at"`
}

// JournalListResponse wraps ordered journal entries for a run with cursor pagination.
type JournalListResponse struct {
	Entries    []JournalEntryView `json:"entries"`
	NextCursor int                `json:"next_cursor,omitempty"`
}
