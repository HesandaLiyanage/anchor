package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/ports"
)

// Executor runs a single claimed agent run through its durable StepContext.
type Executor struct {
	registry *Registry
	runs     ports.RunStore
	journal  ports.JournalStore
	llm      ports.LLM
	tools    ports.ToolInvoker
	logger   *slog.Logger
}

// NewExecutor constructs an Executor wired with all required ports.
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
	return &Executor{
		registry: registry,
		runs:     runs,
		journal:  journal,
		llm:      llm,
		tools:    tools,
		logger:   logger,
	}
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

	entries, err := e.journal.ListJournalEntries(ctx, run.ID)
	if err != nil {
		return fmt.Errorf("load journal for run %s: %w", run.ID, err)
	}

	stepCtx := newStepContext(ctx, run, e.journal, e.llm, e.tools, NewReplayCursor(entries))
	output, err := handler(stepCtx, run.Input)
	if err != nil {
		if errors.Is(err, domain.ErrNonDeterminism) {
			e.logger.Warn("non-deterministic replay detected; marking NEEDS_ATTENTION",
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
