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

	"github.com/HesandaLiyanage/anchor/internal/adapters/postgres"
	"github.com/HesandaLiyanage/anchor/internal/adapters/sysclock"
	"github.com/HesandaLiyanage/anchor/internal/config"
	"github.com/HesandaLiyanage/anchor/internal/observability"
	"github.com/HesandaLiyanage/anchor/internal/service"
	httptransport "github.com/HesandaLiyanage/anchor/internal/transport/http"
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

	store := postgres.NewStore(pool)
	runSvc := service.NewRunService(store, store, sysclock.UUIDGen{})
	sigSvc := service.NewSignalService(store)
	metrics := observability.NewMetrics()
	router := httptransport.NewRouter(runSvc, sigSvc, httptransport.RouterOptions{
		AuthToken:      cfg.Server.AuthToken,
		MaxBodyBytes:   cfg.Server.MaxBodyBytes,
		ReadinessCheck: store.Ping,
		Metrics:        metrics,
	})

	srv := &http.Server{
		Addr:         cfg.Server.Addr,
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	logger.Info("anchor-server listening", "addr", cfg.Server.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("anchor-server exited with error", "error", err)
		os.Exit(1)
	}
}
