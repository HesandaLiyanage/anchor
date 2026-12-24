package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// SignalService delivers external signals and human approvals to runs (D9).
type SignalService struct {
	signals ports.SignalStore
}

// NewSignalService constructs a SignalService backed by SignalStore.
func NewSignalService(signals ports.SignalStore) *SignalService {
	return &SignalService{signals: signals}
}

// DeliverSignal validates inputs and atomically records the signal and wakes a WAITING run.
func (s *SignalService) DeliverSignal(ctx context.Context, runID domain.RunID, name string, payload json.RawMessage) error {
	if runID == "" {
		return errors.New("run_id is required")
	}
	if name == "" {
		return errors.New("signal name is required")
	}
	return s.signals.DeliverSignal(ctx, runID, name, payload)
}
