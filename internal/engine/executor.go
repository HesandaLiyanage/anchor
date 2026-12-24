package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// Executor runs a single claimed agent run through its durable StepContext.
type Executor struct {
	registry   *Registry
	runs       ports.RunStore
	journal    ports.JournalStore
	signals    ports.SignalStore
	llm        ports.LLM
	tools      ports.ToolInvoker
	failpoints ports.Failpoints
	retry      RetryPolicy
	policy     ExecutionPolicy
	logger     *slog.Logger
}

// NewExecutor constructs an Executor wired with all required ports (defaults to ModeAnchor).
func NewExecutor(
	registry *Registry,
	runs ports.RunStore,
	journal ports.JournalStore,
	llm ports.LLM,
	tools ports.ToolInvoker,
	logger *slog.Logger,
) *Executor {
	if logger == nil {
		logger = slog.Default()
	}
	policy, _ := PolicyForMode(string(ModeAnchor))
	return &Executor{
		registry:   registry,
		runs:       runs,
		journal:    journal,
		llm:        llm,
		tools:      tools,
		failpoints: ports.NoopFailpoints{},
		retry:      DefaultRetryPolicy(),
		policy:     policy,
		logger:     logger,
	}
}

// WithPolicy sets the ExecutionPolicy ablation mode (D14).
func (e *Executor) WithPolicy(policy ExecutionPolicy) *Executor {
	e.policy = policy
	return e
}

// WithSignals attaches a SignalStore for durable AwaitSignal steps (D9).
func (e *Executor) WithSignals(signals ports.SignalStore) *Executor {
	e.signals = signals
	return e
}

// WithFailpoints configures deterministic failpoints for protocol boundary testing.
func (e *Executor) WithFailpoints(fp ports.Failpoints) *Executor {
	if fp != nil {
		e.failpoints = fp
	}
	return e
}

// RegisteredAgents returns all "name@version" keys this executor can run (D11).
func (e *Executor) RegisteredAgents() []string {
	return e.registry.RegisteredKeys()
}

// Execute loads the run's journal in one query (D8), replays completed steps,
// runs remaining steps, and persists the terminal state.
func (e *Executor) Execute(ctx context.Context, run domain.Run) error {
	handler, err := e.registry.Lookup(run.AgentName, run.AgentVersion)
	if err != nil {
		failErr := e.runs.FailRun(ctx, run.ID, run.FencingToken, err.Error())
		if failErr != nil {
			return fmt.Errorf("fail unregistered run %s: %w", run.ID, failErr)
		}
		return err
	}

	var cursor *ReplayCursor
	if e.policy.Replay {
		entries, err := e.journal.ListJournalEntries(ctx, run.ID)
		if err != nil {
			return fmt.Errorf("load journal for run %s: %w", run.ID, err)
		}
		cursor = NewReplayCursor(entries)
	} else {
		cursor = NewReplayCursor(nil)
	}

	stepCtx := newStepContext(ctx, run, e.journal, e.signals, e.llm, e.tools, cursor, e.failpoints, e.retry, e.policy)
	output, suspended, err := runWithRecover(handler, stepCtx, run.Input)
	if suspended != nil {
		if suspErr := e.runs.SuspendRun(ctx, run.ID, run.FencingToken, suspended.wakeAt); suspErr != nil {
			return fmt.Errorf("suspend run %s: %w", run.ID, suspErr)
		}
		return nil
	}
	if err != nil {
		if errors.Is(err, domain.ErrNonDeterminism) || errors.Is(err, domain.ErrUnsafeRecovery) {
			e.logger.Warn("run requires manual attention; marking NEEDS_ATTENTION",
				"run_id", run.ID,
				"agent", run.AgentName,
				"fencing_token", run.FencingToken,
				"error", err,
			)
			if naErr := e.runs.MarkNeedsAttention(ctx, run.ID, run.FencingToken, err.Error()); naErr != nil {
				return fmt.Errorf("mark needs_attention %s: %w", run.ID, naErr)
			}
			return nil
		}
		if errors.Is(err, domain.ErrFenced) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
			// Ownership lost or shutdown drain; do not overwrite run state.
			return err
		}

		e.logger.Error("agent execution failed",
			"run_id", run.ID,
			"agent", run.AgentName,
			"fencing_token", run.FencingToken,
			"error", err,
		)
		if failErr := e.runs.FailRun(ctx, run.ID, run.FencingToken, err.Error()); failErr != nil {
			return fmt.Errorf("fail run %s: %w", run.ID, failErr)
		}
		return nil
	}

	if err := e.runs.CompleteRun(ctx, run.ID, run.FencingToken, output); err != nil {
		return fmt.Errorf("complete run %s: %w", run.ID, err)
	}
	return nil
}

func runWithRecover(
	handler anchor.AgentHandler,
	stepCtx *StepContext,
	input json.RawMessage,
) (output json.RawMessage, suspended *suspendSignal, err error) {
	defer func() {
		if r := recover(); r != nil {
			if sig, ok := r.(suspendSignal); ok {
				suspended = &sig
				return
			}
			err = fmt.Errorf("agent panic: %v\n%s", r, string(debug.Stack()))
		}
	}()
	output, err = handler(stepCtx, input)
	return output, nil, err
}
