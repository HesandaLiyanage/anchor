package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// StepContext implements anchor.Context for a single run execution attempt.
type StepContext struct {
	ctx     context.Context
	run     domain.Run
	journal ports.JournalStore
	llm     ports.LLM
	tools   ports.ToolInvoker
	seq     int
}

func newStepContext(
	ctx context.Context,
	run domain.Run,
	journal ports.JournalStore,
	llm ports.LLM,
	tools ports.ToolInvoker,
) *StepContext {
	return &StepContext{
		ctx:     ctx,
		run:     run,
		journal: journal,
		llm:     llm,
		tools:   tools,
	}
}

// Context returns the underlying cancellation context for this run attempt.
func (s *StepContext) Context() context.Context {
	return s.ctx
}

// RunID returns the string identifier of the active run.
func (s *StepContext) RunID() string {
	return string(s.run.ID)
}

// ExecuteLLM invokes the configured LLM port and journals the result.
func (s *StepContext) ExecuteLLM(stepName, prompt string) (json.RawMessage, error) {
	s.seq++
	seq := s.seq

	resp, err := s.llm.Complete(s.ctx, ports.LLMRequest{
		RunID:    s.run.ID,
		StepName: stepName,
		Prompt:   prompt,
	})
	if err != nil {
		return nil, fmt.Errorf("llm step %q: %w", stepName, err)
	}

	entry := domain.JournalEntry{
		RunID:          s.run.ID,
		Seq:            seq,
		StepName:       stepName,
		Kind:           domain.StepKindLLM,
		Status:         domain.EntryStatusResult,
		IdempotencyKey: domain.BuildIdempotencyKey(s.run.ID, seq, stepName),
		Payload:        resp.Output,
		FencingToken:   s.run.FencingToken,
	}
	if err := s.journal.AppendJournalEntry(s.ctx, entry); err != nil {
		return nil, fmt.Errorf("journal llm step %q: %w", stepName, err)
	}

	return resp.Output, nil
}

// ExecuteTool invokes the configured ToolInvoker port and journals the result.
func (s *StepContext) ExecuteTool(stepName, toolName string, mode anchor.ToolMode, input json.RawMessage) (json.RawMessage, error) {
	s.seq++
	seq := s.seq
	idemKey := domain.BuildIdempotencyKey(s.run.ID, seq, stepName)

	res, err := s.tools.Invoke(s.ctx, ports.ToolCall{
		RunID:          s.run.ID,
		StepName:       stepName,
		ToolName:       toolName,
		Mode:           ports.ToolMode(mode),
		IdempotencyKey: idemKey,
		FencingToken:   s.run.FencingToken,
		Input:          input,
	})
	if err != nil {
		return nil, fmt.Errorf("tool step %q (%s): %w", stepName, toolName, err)
	}

	entry := domain.JournalEntry{
		RunID:          s.run.ID,
		Seq:            seq,
		StepName:       stepName,
		Kind:           domain.StepKindTool,
		Status:         domain.EntryStatusResult,
		IdempotencyKey: idemKey,
		Payload:        res.Output,
		FencingToken:   s.run.FencingToken,
	}
	if err := s.journal.AppendJournalEntry(s.ctx, entry); err != nil {
		return nil, fmt.Errorf("journal tool step %q: %w", stepName, err)
	}

	return res.Output, nil
}
