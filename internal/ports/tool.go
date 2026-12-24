package ports

import (
	"context"
	"encoding/json"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// ToolMode declares the side-effect recovery guarantee supported by a tool.
type ToolMode string

const (
	ToolModeQueryable  ToolMode = "queryable"
	ToolModeIdempotent ToolMode = "idempotent"
	ToolModeUnsafe     ToolMode = "unsafe"
)

// ToolCall describes a single outgoing tool invocation.
type ToolCall struct {
	RunID          domain.RunID
	StepName       string
	ToolName       string
	Mode           ToolMode
	IdempotencyKey string
	FencingToken   int64
	Input          json.RawMessage
}

// ToolResult holds the JSON output returned by a tool server.
type ToolResult struct {
	Output json.RawMessage
}

// ToolInvoker is the outgoing port for invoking and querying external tools.
type ToolInvoker interface {
	Invoke(ctx context.Context, call ToolCall) (ToolResult, error)
	Query(ctx context.Context, toolName, idempotencyKey string) (ToolResult, bool, error)
}
