package config_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/HesandaLiyanage/anchor/internal/config"
)

func TestDefaultIsValid(t *testing.T) {
	cfg := config.Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default() should be valid, got: %v", err)
	}
}

func TestLoadFromYAMLAndEnvOverrides(t *testing.T) {
	env := map[string]string{
		"ANCHOR_SERVER_ADDR":        ":19090",
		"ANCHOR_WORKER_CONCURRENCY": "32",
		"ANCHOR_WORKER_LEASE_TTL":   "8s",
		"ANCHOR_LLM_BASE_URL":       "http://127.0.0.1:18081",
	}

	cfgPath := filepath.Join("..", "..", "configs", "default.yaml")
	cfg, err := config.Load(cfgPath, func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Server.Addr != ":19090" {
		t.Fatalf("expected server.addr :19090, got %q", cfg.Server.Addr)
	}
	if cfg.Worker.Concurrency != 32 {
		t.Fatalf("expected worker.concurrency 32, got %d", cfg.Worker.Concurrency)
	}
	if cfg.Worker.LeaseTTL != 8*time.Second {
		t.Fatalf("expected worker.lease_ttl 8s, got %v", cfg.Worker.LeaseTTL)
	}
	if cfg.LLM.BaseURL != "http://127.0.0.1:18081" {
		t.Fatalf("expected llm.base_url override, got %q", cfg.LLM.BaseURL)
	}
}

func TestValidateRejectsInvalidConfig(t *testing.T) {
	cfg := config.Default()
	cfg.Worker.Concurrency = 0
	cfg.LLM.BaseURL = "not-a-url"

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error, got nil")
	}
}
