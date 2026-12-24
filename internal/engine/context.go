package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"time"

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
	replay  *ReplayCursor
	seq     int
}

func newStepContext(
	ctx context.Context,
	run domain.Run,
	journal ports.JournalStore,
	llm ports.LLM,
	tools ports.ToolInvoker,
	replay *ReplayCursor,
) *StepContext {
	if replay == nil {
		replay = NewReplayCursor(nil)
	}
	return &StepContext{
		ctx:     ctx,
		run:     run,
		journal: journal,
		llm:     llm,
		tools:   tools,
		replay:  replay,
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

// ExecuteLLM replays a cached LLM result if present, otherwise invokes ports.LLM and journals it.
func (s *StepContext) ExecuteLLM(stepName, prompt string) (json.RawMessage, error) {
	s.seq++
	seq := s.seq

	reqHash, err := RequestHash(domain.StepKindLLM, stepName, map[string]string{"prompt": prompt})
	if err != nil {
		return nil, err
	}

	if cached, ok, err := s.replay.LookupResult(seq, domain.StepKindLLM, stepName, reqHash); err != nil {
		return nil, err
	} else if ok {
		return cached, nil
	}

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
		RequestHash:    reqHash,
		IdempotencyKey: domain.BuildIdempotencyKey(s.run.ID, seq, stepName),
		Payload:        resp.Output,
		FencingToken:   s.run.FencingToken,
	}
	if err := s.journal.AppendJournalEntry(s.ctx, entry); err != nil {
		return nil, fmt.Errorf("journal llm step %q: %w", stepName, err)
	}

	return resp.Output, nil
}

// ExecuteTool replays a cached tool result if present, otherwise invokes ports.ToolInvoker and journals it.
func (s *StepContext) ExecuteTool(stepName, toolName string, mode anchor.ToolMode, input json.RawMessage) (json.RawMessage, error) {
	s.seq++
	seq := s.seq
	idemKey := domain.BuildIdempotencyKey(s.run.ID, seq, stepName)

	reqHash, err := RequestHash(domain.StepKindTool, stepName, map[string]any{
		"tool":  toolName,
		"input": input,
	})
	if err != nil {
		return nil, err
	}

	if cached, ok, err := s.replay.LookupResult(seq, domain.StepKindTool, stepName, reqHash); err != nil {
		return nil, err
	} else if ok {
		return cached, nil
	}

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
		RequestHash:    reqHash,
		IdempotencyKey: idemKey,
		Payload:        res.Output,
		FencingToken:   s.run.FencingToken,
	}
	if err := s.journal.AppendJournalEntry(s.ctx, entry); err != nil {
		return nil, fmt.Errorf("journal tool step %q: %w", stepName, err)
	}

	return res.Output, nil
}

// ExecuteNow returns a journaled UTC timestamp so replays observe identical time (D10).
func (s *StepContext) ExecuteNow(stepName string) (time.Time, error) {
	s.seq++
	seq := s.seq

	reqHash, err := RequestHash(domain.StepKindNow, stepName, nil)
	if err != nil {
		return time.Time{}, err
	}

	if cached, ok, err := s.replay.LookupResult(seq, domain.StepKindNow, stepName, reqHash); err != nil {
		return time.Time{}, err
	} else if ok {
		var ts time.Time
		if err := json.Unmarshal(cached, &ts); err != nil {
			return time.Time{}, fmt.Errorf("decode cached now step %q: %w", stepName, err)
		}
		return ts, nil
	}

	now := time.Now().UTC()
	payload, err := json.Marshal(now)
	if err != nil {
		return time.Time{}, err
	}

	entry := domain.JournalEntry{
		RunID:          s.run.ID,
		Seq:            seq,
		StepName:       stepName,
		Kind:           domain.StepKindNow,
		Status:         domain.EntryStatusResult,
		RequestHash:    reqHash,
		IdempotencyKey: domain.BuildIdempotencyKey(s.run.ID, seq, stepName),
		Payload:        payload,
		FencingToken:   s.run.FencingToken,
	}
	if err := s.journal.AppendJournalEntry(s.ctx, entry); err != nil {
		return time.Time{}, fmt.Errorf("journal now step %q: %w", stepName, err)
	}
	return now, nil
}

// ExecuteRandom returns a journaled float64 in [0.0, 1.0) so replays observe identical randomness (D10).
func (s *StepContext) ExecuteRandom(stepName string) (float64, error) {
	s.seq++
	seq := s.seq

	reqHash, err := RequestHash(domain.StepKindRandom, stepName, nil)
	if err != nil {
		return 0, err
	}

	if cached, ok, err := s.replay.LookupResult(seq, domain.StepKindRandom, stepName, reqHash); err != nil {
		return 0, err
	} else if ok {
		var val float64
		if err := json.Unmarshal(cached, &val); err != nil {
			return 0, fmt.Errorf("decode cached random step %q: %w", stepName, err)
		}
		return val, nil
	}

	val := rand.Float64() //nolint:gosec // non-cryptographic durable random step
	payload, err := json.Marshal(val)
	if err != nil {
		return 0, err
	}

	entry := domain.JournalEntry{
		RunID:          s.run.ID,
		Seq:            seq,
		StepName:       stepName,
		Kind:           domain.StepKindRandom,
		Status:         domain.EntryStatusResult,
		RequestHash:    reqHash,
		IdempotencyKey: domain.BuildIdempotencyKey(s.run.ID, seq, stepName),
		Payload:        payload,
		FencingToken:   s.run.FencingToken,
	}
	if err := s.journal.AppendJournalEntry(s.ctx, entry); err != nil {
		return 0, fmt.Errorf("journal random step %q: %w", stepName, err)
	}
	return val, nil
}
