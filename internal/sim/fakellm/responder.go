package fakellm

import (
	"encoding/json"
	"fmt"
	"os"
)

// FixtureResponse represents one canned LLM output and its token counts.
type FixtureResponse struct {
	Output           json.RawMessage `json:"output"`
	PromptTokens     int             `json:"prompt_tokens"`
	CompletionTokens int             `json:"completion_tokens"`
}

// FixtureSet maps step names to canned LLM responses loaded from a JSON file.
type FixtureSet struct {
	DefaultResponse FixtureResponse            `json:"default_response"`
	Responses       map[string]FixtureResponse `json:"responses"`
}

// Responder selects deterministic responses from a FixtureSet.
type Responder struct {
	fixtures FixtureSet
}

// LoadResponder reads a JSON fixture file from disk and builds a Responder.
func LoadResponder(path string) (*Responder, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read fakellm fixtures %q: %w", path, err)
	}
	var set FixtureSet
	if err := json.Unmarshal(raw, &set); err != nil {
		return nil, fmt.Errorf("parse fakellm fixtures %q: %w", path, err)
	}
	if len(set.DefaultResponse.Output) == 0 {
		return nil, fmt.Errorf("fakellm fixtures %q missing default_response.output", path)
	}
	return &Responder{fixtures: set}, nil
}

// Respond returns the configured fixture response for stepName (or the default).
func (r *Responder) Respond(stepName string) FixtureResponse {
	if resp, ok := r.fixtures.Responses[stepName]; ok {
		return resp
	}
	return r.fixtures.DefaultResponse
}
