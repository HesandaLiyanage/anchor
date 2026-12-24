package engine

import (
	"encoding/json"
	"fmt"

	"github.com/HesandaLiyanage/anchor/internal/domain"
)

// ReplayCursor holds a run's loaded journal entries indexed by sequence number
// for O(1) lookup and request-hash determinism verification during replay (D3, D8).
type ReplayCursor struct {
	results map[int]domain.JournalEntry
	intents map[int]domain.JournalEntry
}

// NewReplayCursor indexes an ordered slice of journal entries for replay.
func NewReplayCursor(entries []domain.JournalEntry) *ReplayCursor {
	c := &ReplayCursor{
		results: make(map[int]domain.JournalEntry, len(entries)),
		intents: make(map[int]domain.JournalEntry),
	}
	for _, e := range entries {
		switch e.Status {
		case domain.EntryStatusResult:
			c.results[e.Seq] = e
		case domain.EntryStatusIntent:
			c.intents[e.Seq] = e
		}
	}
	return c
}

// LookupResult checks whether sequence `seq` already has a committed result in the journal.
// If present, it verifies that kind, stepName, and requestHash match; any mismatch returns
// domain.ErrNonDeterminism (D3).
func (c *ReplayCursor) LookupResult(seq int, kind domain.StepKind, stepName, reqHash string) (json.RawMessage, bool, error) {
	entry, ok := c.results[seq]
	if !ok {
		return nil, false, nil
	}

	if entry.Kind != kind || entry.StepName != stepName || (entry.RequestHash != "" && entry.RequestHash != reqHash) {
		return nil, false, fmt.Errorf(
			"replay mismatch at seq=%d: journal has (kind=%s step=%q hash=%s), agent requested (kind=%s step=%q hash=%s): %w",
			seq, entry.Kind, entry.StepName, entry.RequestHash, kind, stepName, reqHash, domain.ErrNonDeterminism,
		)
	}

	return entry.Payload, true, nil
}

// LookupIntent checks whether sequence `seq` has a recorded INTENT entry (indicating a prior
// attempt started this side effect before crashing). Verifies determinism on the intent too.
func (c *ReplayCursor) LookupIntent(seq int, kind domain.StepKind, stepName, reqHash string) (domain.JournalEntry, bool, error) {
	entry, ok := c.intents[seq]
	if !ok {
		return domain.JournalEntry{}, false, nil
	}
	if entry.Kind != kind || entry.StepName != stepName || (entry.RequestHash != "" && entry.RequestHash != reqHash) {
		return domain.JournalEntry{}, false, fmt.Errorf(
			"replay intent mismatch at seq=%d: journal has (kind=%s step=%q hash=%s), agent requested (kind=%s step=%q hash=%s): %w",
			seq, entry.Kind, entry.StepName, entry.RequestHash, kind, stepName, reqHash, domain.ErrNonDeterminism,
		)
	}
	return entry, true, nil
}
