package llmhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

type wireRequest struct {
	RunID    string `json:"run_id"`
	StepName string `json:"step_name"`
	Prompt   string `json:"prompt"`
}

type wireResponse struct {
	Output           json.RawMessage `json:"output"`
	PromptTokens     int             `json:"prompt_tokens"`
	CompletionTokens int             `json:"completion_tokens"`
}

// Client implements ports.LLM over HTTP.
type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient constructs an HTTP LLM adapter from LLMConfig.
func NewClient(cfg config.LLMConfig) *Client {
	return &Client{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		http:    &http.Client{Timeout: cfg.Timeout},
	}
}

// Complete sends a completion request to the configured LLM HTTP endpoint.
func (c *Client) Complete(ctx context.Context, req ports.LLMRequest) (ports.LLMResponse, error) {
	body, err := json.Marshal(wireRequest{
		RunID:    string(req.RunID),
		StepName: req.StepName,
		Prompt:   req.Prompt,
	})
	if err != nil {
		return ports.LLMResponse{}, fmt.Errorf("marshal llm request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/complete", bytes.NewReader(body))
	if err != nil {
		return ports.LLMResponse{}, fmt.Errorf("build llm http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return ports.LLMResponse{}, fmt.Errorf("send llm http request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return ports.LLMResponse{}, fmt.Errorf("llm http status %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	var out wireResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return ports.LLMResponse{}, fmt.Errorf("decode llm response: %w", err)
	}
	return ports.LLMResponse{
		Output:           out.Output,
		PromptTokens:     out.PromptTokens,
		CompletionTokens: out.CompletionTokens,
	}, nil
}
