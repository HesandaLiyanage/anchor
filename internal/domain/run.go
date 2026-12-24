package domain

import (
	"encoding/json"
	"time"
)

// RunID uniquely identifies an agent execution run.
type RunID string

// RunStatus represents the lifecycle state of a run.
type RunStatus string

const (
	RunStatusPending        RunStatus = "PENDING"
	RunStatusRunning        RunStatus = "RUNNING"
	RunStatusWaiting        RunStatus = "WAITING"
	RunStatusCompleted      RunStatus = "COMPLETED"
	RunStatusFailed         RunStatus = "FAILED"
	RunStatusNeedsAttention RunStatus = "NEEDS_ATTENTION"
)

// Run represents a single execution of a registered agent.
type Run struct {
	ID             RunID
	AgentName      string
	AgentVersion   string
	Status         RunStatus
	Input          json.RawMessage
	Output         json.RawMessage
	Error          string
	FencingToken   int64
	LeaseOwner     string
	LeaseExpiresAt *time.Time
	Attempt        int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	CompletedAt    *time.Time
}
