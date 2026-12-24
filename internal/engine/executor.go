package engine

import (
	"context"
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

// Execute runs the registered agent for `run` and persists its terminal state.
func (e *Executor) Execute(ctx context.Context, run domain.Run) error {
	handler, err := e.registry.Lookup(run.AgentName, run.AgentVersion)
	if err != nil {
		failErr := e.runs.FailRun(ctx, run.ID, run.FencingToken, err.Error())
		if failErr != nil {
			return fmt.Errorf("fail unregistered run %s: %w", run.ID, failErr)
		}
		return err
	}

	stepCtx := newStepContext(ctx, run, e.journal, e.llm, e.tools)
	output, err := handler(stepCtx, run.Input)
	if err != nil {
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
