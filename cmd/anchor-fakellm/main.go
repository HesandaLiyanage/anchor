package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/sim/fakellm"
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

	responder, err := fakellm.LoadResponder(cfg.Sim.FakeLLMFixtures)
	if err != nil {
		logger.Error("load fakellm fixtures failed", "error", err)
		os.Exit(1)
	}

	srv := fakellm.NewServer(responder, fakellm.NewLedger())
	httpSrv := &http.Server{
		Addr:         cfg.Sim.FakeLLMAddr,
		Handler:      srv.Handler(),
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	logger.Info("anchor-fakellm listening", "addr", cfg.Sim.FakeLLMAddr)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("anchor-fakellm exited with error", "error", err)
		os.Exit(1)
	}
}
