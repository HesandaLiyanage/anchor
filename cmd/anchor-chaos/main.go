package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/HesandaLiyanage/anchor/client"
	"github.com/HesandaLiyanage/anchor/internal/chaos"
	"github.com/HesandaLiyanage/anchor/internal/config"
)

func main() {
	cfgPath := flag.String("config", "", "path to YAML config file")
	outPath := flag.String("output", "", "optional path to write JSON report")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	cfg, err := config.Load(*cfgPath, os.Getenv)
	if err != nil {
		logger.Error("load config failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	apiClient := client.New(cfg.Chaos.ServerURL, cfg.Server.WriteTimeout)
	supervisor := chaos.NewSupervisor(cfg.Chaos.WorkerBin, cfg.Chaos.WorkerCount, os.Environ(), logger)
	runner := chaos.NewRunner(cfg.Chaos, apiClient, supervisor, logger)

	report, err := runner.Run(ctx)
	if err != nil {
		logger.Error("chaos run failed", "error", err)
		os.Exit(1)
	}

	fmt.Print(report.FormatText())

	if *outPath != "" {
		if err := report.WriteJSON(*outPath); err != nil {
			logger.Error("write json report failed", "error", err)
			os.Exit(1)
		}
	}
}
