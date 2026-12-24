package engine

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// suspendSignal is an internal sentinel panic recovered by Executor so user code
// cannot accidentally swallow durable suspension (D4).
type suspendSignal struct {
	wakeAt *time.Time
}

type waitIntentPayload struct {
	WakeAt *time.Time `json:"wake_at,omitempty"`
}

type signalResultPayload struct {
	TimedOut bool            `json:"timed_out"`
	Payload  json.RawMessage `json:"payload,omitempty"`
}

func (s *StepContext) suspend(wakeAt *time.Time) {
	s.suspended = true
	panic(suspendSignal{wakeAt: wakeAt})
}

// ExecuteAwaitSignal implements durable signal waiting with optional timeout (D4, D9).
func (s *StepContext) ExecuteAwaitSignal(stepName, signalName string, timeout time.Duration) (json.RawMessage, error) {
	if s.suspended {
		panic(suspendSignal{})
	}
	s.seq++
	seq := s.seq
	idemKey := domain.BuildIdempotencyKey(s.run.ID, seq, stepName)

	reqHash, err := RequestHash(domain.StepKindSignal, stepName, map[string]any{
		"signal":  signalName,
		"timeout": timeout.String(),
	})
	if err != nil {
		return nil, err
	}

	// 1. Replay committed signal result if already journaled.
	if cached, ok, err := s.replay.LookupResult(seq, domain.StepKindSignal, stepName, reqHash); err != nil {
		return nil, err
	} else if ok {
		var res signalResultPayload
		if err := json.Unmarshal(cached, &res); err != nil {
			return nil, fmt.Errorf("decode cached signal step %q: %w", stepName, err)
		}
		if res.TimedOut {
			return nil, anchor.ErrSignalTimeout
		}
		return res.Payload, nil
	}

	// 2. Check if signal has already been delivered in signals table.
	if s.signals != nil {
		sig, found, err := s.signals.GetSignal(s.ctx, s.run.ID, signalName)
		if err != nil {
			return nil, fmt.Errorf("get signal %q: %w", signalName, err)
		}
		if found {
			raw, err := json.Marshal(signalResultPayload{TimedOut: false, Payload: sig.Payload})
			if err != nil {
				return nil, err
			}
			entry := domain.JournalEntry{
				RunID:          s.run.ID,
				Seq:            seq,
				StepName:       stepName,
				Kind:           domain.StepKindSignal,
				Status:         domain.EntryStatusResult,
				RequestHash:    reqHash,
				IdempotencyKey: idemKey,
				Payload:        raw,
				FencingToken:   s.run.FencingToken,
			}
			if err := s.journal.AppendJournalEntry(s.ctx, entry); err != nil {
				return nil, fmt.Errorf("journal signal step %q: %w", stepName, err)
			}
			return sig.Payload, nil
		}
	}

	// 3. Signal not yet present: check existing intent for wake_at deadline, or write new intent.
	now := time.Now().UTC()
	intentEntry, hasIntent, err := s.replay.LookupIntent(seq, domain.StepKindSignal, stepName, reqHash)
	if err != nil {
		return nil, err
	}

	var wakeAt *time.Time
	if hasIntent {
		var ip waitIntentPayload
		if err := json.Unmarshal(intentEntry.Payload, &ip); err == nil {
			wakeAt = ip.WakeAt
		}
		if wakeAt != nil && !now.Before(*wakeAt) {
			// Signal timed out! Journal timeout so future replays are deterministic.
			raw, err := json.Marshal(signalResultPayload{TimedOut: true})
			if err != nil {
				return nil, err
			}
			entry := domain.JournalEntry{
				RunID:          s.run.ID,
				Seq:            seq,
				StepName:       stepName,
				Kind:           domain.StepKindSignal,
				Status:         domain.EntryStatusResult,
				RequestHash:    reqHash,
				IdempotencyKey: idemKey,
				Payload:        raw,
				FencingToken:   s.run.FencingToken,
			}
			if err := s.journal.AppendJournalEntry(s.ctx, entry); err != nil {
				return nil, fmt.Errorf("journal signal timeout %q: %w", stepName, err)
			}
			return nil, anchor.ErrSignalTimeout
		}
		s.suspend(wakeAt)
	}

	if timeout > 0 {
		t := now.Add(timeout)
		wakeAt = &t
	}
	intentRaw, err := json.Marshal(waitIntentPayload{WakeAt: wakeAt})
	if err != nil {
		return nil, err
	}
	if err := s.journal.AppendJournalEntry(s.ctx, domain.JournalEntry{
		RunID:          s.run.ID,
		Seq:            seq,
		StepName:       stepName,
		Kind:           domain.StepKindSignal,
		Status:         domain.EntryStatusIntent,
		RequestHash:    reqHash,
		IdempotencyKey: idemKey,
		Payload:        intentRaw,
		FencingToken:   s.run.FencingToken,
	}); err != nil {
		return nil, fmt.Errorf("journal signal intent %q: %w", stepName, err)
	}

	s.suspend(wakeAt)
	return nil, nil
}

// ExecuteSleep suspends the run until duration elapses, releasing the worker (D2, D4).
func (s *StepContext) ExecuteSleep(stepName string, duration time.Duration) error {
	if s.suspended {
		panic(suspendSignal{})
	}
	s.seq++
	seq := s.seq
	idemKey := domain.BuildIdempotencyKey(s.run.ID, seq, stepName)

	reqHash, err := RequestHash(domain.StepKindTimer, stepName, map[string]string{
		"duration": duration.String(),
	})
	if err != nil {
		return err
	}

	if _, ok, err := s.replay.LookupResult(seq, domain.StepKindTimer, stepName, reqHash); err != nil {
		return err
	} else if ok {
		return nil
	}

	now := time.Now().UTC()
	intentEntry, hasIntent, err := s.replay.LookupIntent(seq, domain.StepKindTimer, stepName, reqHash)
	if err != nil {
		return err
	}

	if hasIntent {
		var ip waitIntentPayload
		if err := json.Unmarshal(intentEntry.Payload, &ip); err == nil && ip.WakeAt != nil {
			if !now.Before(*ip.WakeAt) {
				if err := s.journal.AppendJournalEntry(s.ctx, domain.JournalEntry{
					RunID:          s.run.ID,
					Seq:            seq,
					StepName:       stepName,
					Kind:           domain.StepKindTimer,
					Status:         domain.EntryStatusResult,
					RequestHash:    reqHash,
					IdempotencyKey: idemKey,
					Payload:        json.RawMessage(`{"fired":true}`),
					FencingToken:   s.run.FencingToken,
				}); err != nil {
					return fmt.Errorf("journal timer result %q: %w", stepName, err)
				}
				return nil
			}
			s.suspend(ip.WakeAt)
		}
	}

	wakeAt := now.Add(duration)
	intentRaw, err := json.Marshal(waitIntentPayload{WakeAt: &wakeAt})
	if err != nil {
		return err
	}
	if err := s.journal.AppendJournalEntry(s.ctx, domain.JournalEntry{
		RunID:          s.run.ID,
		Seq:            seq,
		StepName:       stepName,
		Kind:           domain.StepKindTimer,
		Status:         domain.EntryStatusIntent,
		RequestHash:    reqHash,
		IdempotencyKey: idemKey,
		Payload:        intentRaw,
		FencingToken:   s.run.FencingToken,
	}); err != nil {
		return fmt.Errorf("journal timer intent %q: %w", stepName, err)
	}

	s.suspend(&wakeAt)
	return nil
}
