package anchor

import (
	"encoding/json"
	"fmt"
)

// LLM executes a durable AI model completion step and decodes its JSON output into Out.
func LLM[Out any](ctx Context, stepName, prompt string) (Out, error) {
	var zero Out
	raw, err := ctx.ExecuteLLM(stepName, prompt)
	if err != nil {
		return zero, err
	}
	var out Out
	if err := json.Unmarshal(raw, &out); err != nil {
		return zero, fmt.Errorf("decode llm step %q output: %w", stepName, err)
	}
	return out, nil
}

// Tool executes a durable external tool call step and decodes its JSON output into Out.
func Tool[In, Out any](ctx Context, stepName string, def ToolDef[In, Out], in In) (Out, error) {
	var zero Out
	rawIn, err := json.Marshal(in)
	if err != nil {
		return zero, fmt.Errorf("encode tool step %q input: %w", stepName, err)
	}
	rawOut, err := ctx.ExecuteTool(stepName, def.Name, def.Mode, rawIn)
	if err != nil {
		return zero, err
	}
	var out Out
	if err := json.Unmarshal(rawOut, &out); err != nil {
		return zero, fmt.Errorf("decode tool step %q output: %w", stepName, err)
	}
	return out, nil
}
