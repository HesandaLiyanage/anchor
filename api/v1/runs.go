package v1

import (
	"encoding/json"
	"time"
)

// CreateRunRequest is the wire payload for POST /v1/runs.
type CreateRunRequest struct {
	AgentName    string          `json:"agent_name"`
	AgentVersion string          `json:"agent_version,omitempty"`
	Input        json.RawMessage `json:"input"`
}

// RunView is the public wire representation of a run.
type RunView struct {
	ID           string          `json:"id"`
	AgentName    string          `json:"agent_name"`
	AgentVersion string          `json:"agent_version"`
	Status       string          `json:"status"`
	Input        json.RawMessage `json:"input"`
	Output       json.RawMessage `json:"output,omitempty"`
	Error        string          `json:"error,omitempty"`
	FencingToken int64           `json:"fencing_token"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	CompletedAt  *time.Time      `json:"completed_at,omitempty"`
}
