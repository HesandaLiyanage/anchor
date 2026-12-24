package domain

import (
	"encoding/json"
	"fmt"
	"time"
)

// StepKind identifies what kind of durable step a journal entry records.
type StepKind string

const (
	StepKindLLM    StepKind = "llm"
	StepKindTool   StepKind = "tool"
	StepKindSignal StepKind = "signal"
	StepKindTimer  StepKind = "timer"
	StepKindNow    StepKind = "now"
	StepKindRandom StepKind = "random"
)

// EntryStatus marks whether a journal entry records an intent or a committed result.
type EntryStatus string

const (
	EntryStatusIntent EntryStatus = "intent"
	EntryStatusResult EntryStatus = "result"
)

// JournalEntry is a single durable record in a run's execution log.
type JournalEntry struct {
	RunID          RunID
	Seq            int
	StepName       string
	Kind           StepKind
	Status         EntryStatus
	RequestHash    string
	IdempotencyKey string
	Payload        json.RawMessage
	FencingToken   int64
	CreatedAt      time.Time
}

// BuildIdempotencyKey constructs the deterministic idempotency key for a step.
func BuildIdempotencyKey(runID RunID, seq int, stepName string) string {
	return fmt.Sprintf("%s:%d:%s", runID, seq, stepName)
}
