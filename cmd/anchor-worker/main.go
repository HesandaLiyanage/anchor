package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/HesandaLiyanage/anchor"
	"github.com/HesandaLiyanage/anchor/examples/provision"
	"github.com/HesandaLiyanage/anchor/internal/adapters/llmhttp"
	"github.com/HesandaLiyanage/anchor/internal/adapters/postgres"
	"github.com/HesandaLiyanage/anchor/internal/adapters/toolhttp"
	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/engine"
	"github.com/HesandaLiyanage/anchor/internal/worker"
)

func main() {
	cfgPath := flag.String("config", "", "path to YAML config file")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load(*cfgPath, os.Getenv)
	if err != nil {
		logger.Error("load config failed", "error", err)
		os.Exit(1)
	}

	if err := postgres.Migrate(cfg.Database.DSN); err != nil {
		logger.Error("migrate database failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.Database)
	if err != nil {
		logger.Error("connect postgres failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	policy, err := engine.PolicyForMode(cfg.Worker.Mode)
	if err != nil {
		logger.Error("invalid worker mode", "mode", cfg.Worker.Mode, "error", err)
		os.Exit(1)
	}

	store := postgres.NewStore(pool)
	if !policy.DBFence {
		store.WithFencingDisabled()
	}
	llmClient := llmhttp.NewClient(cfg.LLM)
	toolClient := toolhttp.NewClient(cfg.Tools)

	registry := engine.NewRegistry()
	registry.Register(provision.AgentName, provision.AgentVersion, anchor.TypedAgent(provision.Agent))
	registry.Register(provision.ApprovalAgentName, provision.AgentVersion, anchor.TypedAgent(provision.ApprovalAgent))

	executor := engine.NewExecutor(registry, store, store, llmClient, toolClient, logger).
		WithSignals(store).
		WithPolicy(policy)
	poolRunner := worker.NewPool(cfg.Worker, store, executor, logger)

	logger.Info("anchor-worker started", "worker_id", cfg.Worker.ID, "mode", policy.Mode, "concurrency", cfg.Worker.Concurrency)
	if err := poolRunner.Run(ctx); err != nil {
		logger.Error("anchor-worker exited with error", "error", err)
		os.Exit(1)
	}
	logger.Info("anchor-worker stopped", "worker_id", cfg.Worker.ID)
}
