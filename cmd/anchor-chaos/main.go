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
	modeFlag := flag.String("mode", "", "execution mode override (naive|checkpoint|anchor-unfenced|anchor)")
	outPath := flag.String("output", "", "optional path to write JSON report")
	schedPath := flag.String("schedule", "", "optional path to write deterministic fault schedule JSON")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	cfg, err := config.Load(*cfgPath, os.Getenv)
	if err != nil {
		logger.Error("load config failed", "error", err)
		os.Exit(1)
	}

	mode := cfg.Worker.Mode
	if *modeFlag != "" {
		mode = *modeFlag
	}
	if mode == "" {
		mode = "anchor"
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	workerEnv := append(os.Environ(), "ANCHOR_WORKER_MODE="+mode)
	apiClient := client.New(cfg.Chaos.ServerURL, cfg.Server.WriteTimeout)
	supervisor := chaos.NewSupervisor(cfg.Chaos.WorkerBin, cfg.Chaos.WorkerCount, workerEnv, logger)
	runner := chaos.NewRunner(cfg.Chaos, mode, apiClient, supervisor, logger)

	report, sched, err := runner.Run(ctx)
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
	if *schedPath != "" {
		if err := chaos.WriteScheduleJSON(*schedPath, sched); err != nil {
			logger.Error("write schedule json failed", "error", err)
			os.Exit(1)
		}
	}
}
