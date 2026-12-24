package engine

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// Named failpoint boundaries for deterministic protocol verification.
const (
	FailpointBeforeIntent          = "before_intent"
	FailpointAfterIntentBeforeCall = "after_intent_before_call"
	FailpointAfterCallBeforeResult = "after_call_before_result"
	FailpointAfterResult           = "after_result"
)

// executeSideEffect runs the two-phase Intent -> Call -> Result protocol and D5 recovery table.
func (s *StepContext) executeSideEffect(
	stepName, toolName string,
	mode anchor.ToolMode,
	input json.RawMessage,
) (json.RawMessage, error) {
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

	// 1. Committed RESULT already in journal -> return cached immediately.
	if cached, ok, err := s.replay.LookupResult(seq, domain.StepKindTool, stepName, reqHash); err != nil {
		return nil, err
	} else if ok {
		return cached, nil
	}

	// 2. If intent protocol is disabled (naive / checkpoint baselines), invoke directly then journal RESULT.
	if !s.policy.Intent {
		res, err := s.invokeToolWithPolicy(stepName, toolName, mode, idemKey, input)
		if err != nil {
			return nil, err
		}
		return s.commitToolResult(seq, stepName, idemKey, reqHash, res.Output)
	}

	// 3. Check for an unresolved INTENT left by a crashed previous attempt (D5).
	_, hasIntent, err := s.replay.LookupIntent(seq, domain.StepKindTool, stepName, reqHash)
	if err != nil {
		return nil, err
	}

	if hasIntent {
		return s.recoverUnresolvedIntent(seq, stepName, toolName, mode, idemKey, reqHash, input)
	}

	// 3. Fresh execution: write INTENT (fenced) -> invoke tool -> write RESULT (fenced).
	if err := s.failpoints.Hit(FailpointBeforeIntent); err != nil {
		return nil, err
	}

	intentEntry := domain.JournalEntry{
		RunID:          s.run.ID,
		Seq:            seq,
		StepName:       stepName,
		Kind:           domain.StepKindTool,
		Status:         domain.EntryStatusIntent,
		RequestHash:    reqHash,
		IdempotencyKey: idemKey,
		Payload:        input,
		FencingToken:   s.run.FencingToken,
	}
	if err := s.journal.AppendJournalEntry(s.ctx, intentEntry); err != nil {
		return nil, fmt.Errorf("journal intent for tool step %q: %w", stepName, err)
	}

	if err := s.failpoints.Hit(FailpointAfterIntentBeforeCall); err != nil {
		return nil, err
	}

	res, err := s.invokeToolWithPolicy(stepName, toolName, mode, idemKey, input)
	if err != nil {
		return nil, err
	}

	if err := s.failpoints.Hit(FailpointAfterCallBeforeResult); err != nil {
		return nil, err
	}

	return s.commitToolResult(seq, stepName, idemKey, reqHash, res.Output)
}

func (s *StepContext) recoverUnresolvedIntent(
	seq int,
	stepName, toolName string,
	mode anchor.ToolMode,
	idemKey, reqHash string,
	input json.RawMessage,
) (json.RawMessage, error) {
	switch ports.ToolMode(mode) {
	case ports.ToolModeQueryable:
		// Query the external service first: if the effect already happened, record RESULT without re-calling.
		existing, found, err := s.tools.Query(s.ctx, toolName, idemKey)
		if err != nil {
			return nil, fmt.Errorf("query tool step %q (%s): %w", stepName, toolName, err)
		}
		if found {
			return s.commitToolResult(seq, stepName, idemKey, reqHash, existing.Output)
		}
		res, err := s.invokeToolWithPolicy(stepName, toolName, mode, idemKey, input)
		if err != nil {
			return nil, err
		}
		return s.commitToolResult(seq, stepName, idemKey, reqHash, res.Output)

	case ports.ToolModeIdempotent:
		// Safe to re-invoke with the exact same Idempotency-Key and new fencing token.
		res, err := s.invokeToolWithPolicy(stepName, toolName, mode, idemKey, input)
		if err != nil {
			return nil, err
		}
		return s.commitToolResult(seq, stepName, idemKey, reqHash, res.Output)

	default:
		// Unsafe tool with unresolved intent: NEVER auto-retry; escalate to NEEDS_ATTENTION (D5).
		return nil, fmt.Errorf("step %q (%s) key=%s: %w", stepName, toolName, idemKey, domain.ErrUnsafeRecovery)
	}
}

func (s *StepContext) invokeToolWithPolicy(
	stepName, toolName string,
	mode anchor.ToolMode,
	idemKey string,
	input json.RawMessage,
) (ports.ToolResult, error) {
	token := s.run.FencingToken
	if !s.policy.ResourceFence {
		token = 0
	}
	call := ports.ToolCall{
		RunID:          s.run.ID,
		StepName:       stepName,
		ToolName:       toolName,
		Mode:           ports.ToolMode(mode),
		IdempotencyKey: idemKey,
		FencingToken:   token,
		Input:          input,
	}

	maxAttempts := s.retry.MaxAttempts
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	// Unsafe tools are never auto-retried after a call attempt (could duplicate on lost response).
	if ports.ToolMode(mode) == ports.ToolModeUnsafe {
		maxAttempts = 1
	}

	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			// For Queryable tools under Anchor's intent protocol, query before retrying so
			// we never duplicate an effect whose response was lost.
			if s.policy.Intent && ports.ToolMode(mode) == ports.ToolModeQueryable {
				if existing, found, qErr := s.tools.Query(s.ctx, toolName, idemKey); qErr == nil && found {
					return existing, nil
				}
			}
			select {
			case <-s.ctx.Done():
				return ports.ToolResult{}, s.ctx.Err()
			case <-time.After(retryDelay(s.retry, attempt-1)):
			}
		}

		res, err := s.tools.Invoke(s.ctx, call)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if !isRetryable(err) {
			break
		}
	}

	return ports.ToolResult{}, fmt.Errorf("tool step %q (%s): %w", stepName, toolName, lastErr)
}

func (s *StepContext) commitToolResult(
	seq int,
	stepName, idemKey, reqHash string,
	output json.RawMessage,
) (json.RawMessage, error) {
	entry := domain.JournalEntry{
		RunID:          s.run.ID,
		Seq:            seq,
		StepName:       stepName,
		Kind:           domain.StepKindTool,
		Status:         domain.EntryStatusResult,
		RequestHash:    reqHash,
		IdempotencyKey: idemKey,
		Payload:        output,
		FencingToken:   s.run.FencingToken,
	}
	if err := s.journal.AppendJournalEntry(s.ctx, entry); err != nil {
		return nil, fmt.Errorf("journal result for tool step %q: %w", stepName, err)
	}
	if err := s.failpoints.Hit(FailpointAfterResult); err != nil {
		return nil, err
	}
	return output, nil
}
