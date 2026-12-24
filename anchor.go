package anchor

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// ToolMode declares the side-effect recovery guarantee of a tool.
type ToolMode string

const (
	ToolQueryable  ToolMode = "queryable"
	ToolIdempotent ToolMode = "idempotent"
	ToolUnsafe     ToolMode = "unsafe"
)

// ToolDef describes a typed external tool invocable from durable agent code.
type ToolDef[In, Out any] struct {
	Name string
	Mode ToolMode
}

// Context is the durable execution context passed to every Anchor agent.
type Context interface {
	Context() context.Context
	RunID() string
	ExecuteLLM(stepName, prompt string) (json.RawMessage, error)
	ExecuteTool(stepName, toolName string, mode ToolMode, input json.RawMessage) (json.RawMessage, error)
	ExecuteNow(stepName string) (time.Time, error)
	ExecuteRandom(stepName string) (float64, error)
	ExecuteAwaitSignal(stepName, signalName string, timeout time.Duration) (json.RawMessage, error)
	ExecuteSleep(stepName string, duration time.Duration) error
}

// AgentHandler is the untyped execution signature stored in the runtime registry.
type AgentHandler func(ctx Context, rawInput json.RawMessage) (json.RawMessage, error)

// TypedAgent adapts a strongly-typed Go agent function into an AgentHandler.
func TypedAgent[In, Out any](fn func(ctx Context, in In) (Out, error)) AgentHandler {
	return func(ctx Context, rawInput json.RawMessage) (json.RawMessage, error) {
		var in In
		if len(rawInput) > 0 {
			if err := json.Unmarshal(rawInput, &in); err != nil {
				return nil, fmt.Errorf("decode agent input: %w", err)
			}
		}
		out, err := fn(ctx, in)
		if err != nil {
			return nil, err
		}
		rawOut, err := json.Marshal(out)
		if err != nil {
			return nil, fmt.Errorf("encode agent output: %w", err)
		}
		return rawOut, nil
	}
}
