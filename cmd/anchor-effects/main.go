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
	"github.com/HesandaLiyanage/anchor/internal/sim/effects"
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

	srv := effects.NewServer(effects.NewLedger(), effects.Options{
		Delay:            cfg.Sim.EffectsDelay,
		EnforceFencing:   cfg.Sim.EnforceFencing,
		LostResponseRate: cfg.Sim.LostResponseRate,
		FaultSeed:        cfg.Sim.FaultSeed,
	})
	httpSrv := &http.Server{
		Addr:         cfg.Sim.EffectsAddr,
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

	logger.Info("anchor-effects listening", "addr", cfg.Sim.EffectsAddr)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("anchor-effects exited with error", "error", err)
		os.Exit(1)
	}
}
