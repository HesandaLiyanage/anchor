package toolhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	toolproto "github.com/HesandaLiyanage/anchor/api/toolproto/v1"
	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// Client implements ports.ToolInvoker over HTTP using toolproto/v1 headers.
type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient constructs an HTTP tool adapter from ToolsConfig.
func NewClient(cfg config.ToolsConfig) *Client {
	return &Client{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		http:    &http.Client{Timeout: cfg.Timeout},
	}
}

// Invoke sends a tool invocation to POST {baseURL}/v1/tools/{toolName}.
func (c *Client) Invoke(ctx context.Context, call ports.ToolCall) (ports.ToolResult, error) {
	input := call.Input
	if len(input) == 0 {
		input = json.RawMessage(`{}`)
	}

	endpoint := c.baseURL + "/v1/tools/" + url.PathEscape(call.ToolName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(input))
	if err != nil {
		return ports.ToolResult{}, fmt.Errorf("build tool http request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(toolproto.HeaderIdempotencyKey, call.IdempotencyKey)
	req.Header.Set(toolproto.HeaderFencingToken, strconv.FormatInt(call.FencingToken, 10))
	req.Header.Set(toolproto.HeaderRunID, string(call.RunID))
	req.Header.Set(toolproto.HeaderStepName, call.StepName)
	req.Header.Set(toolproto.HeaderToolMode, string(call.Mode))

	resp, err := c.http.Do(req)
	if err != nil {
		return ports.ToolResult{}, fmt.Errorf("send tool http request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusPreconditionFailed || resp.StatusCode == http.StatusConflict {
		return ports.ToolResult{}, fmt.Errorf("tool %s rejected token %d: %w", call.ToolName, call.FencingToken, domain.ErrFenced)
	}
	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return ports.ToolResult{}, fmt.Errorf("tool %s http status %d: %s", call.ToolName, resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return ports.ToolResult{}, fmt.Errorf("read tool response: %w", err)
	}
	return ports.ToolResult{Output: json.RawMessage(raw)}, nil
}

// Query checks GET {baseURL}/v1/tools/{toolName}/effects/{idempotencyKey} to determine
// whether a Queryable tool call already succeeded before a worker crash (D5).
func (c *Client) Query(ctx context.Context, toolName, idempotencyKey string) (ports.ToolResult, bool, error) {
	endpoint := c.baseURL + "/v1/tools/" + url.PathEscape(toolName) + "/effects/" + url.PathEscape(idempotencyKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ports.ToolResult{}, false, fmt.Errorf("build tool query request: %w", err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return ports.ToolResult{}, false, fmt.Errorf("send tool query request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return ports.ToolResult{}, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return ports.ToolResult{}, false, fmt.Errorf("tool query %s status %d: %s", toolName, resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return ports.ToolResult{}, false, fmt.Errorf("read tool query response: %w", err)
	}
	return ports.ToolResult{Output: json.RawMessage(raw)}, true, nil
}
