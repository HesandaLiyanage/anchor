package ports

import (
	"context"
	"encoding/json"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// LLMRequest represents a single durable LLM step invocation.
type LLMRequest struct {
	RunID    domain.RunID
	StepName string
	Prompt   string
}

// LLMResponse captures the structured JSON output and token usage from an LLM call.
type LLMResponse struct {
	Output           json.RawMessage
	PromptTokens     int
	CompletionTokens int
}

// LLM is the outgoing port for invoking an AI model.
type LLM interface {
	Complete(ctx context.Context, req LLMRequest) (LLMResponse, error)
}
