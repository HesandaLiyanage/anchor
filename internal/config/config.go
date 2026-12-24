package config

import "time"

// Config holds all runtime configuration for Anchor binaries and adapters.
// All defaults live exclusively in Default().
type Config struct {
	Database DatabaseConfig `yaml:"database"`
	Server   ServerConfig   `yaml:"server"`
	Worker   WorkerConfig   `yaml:"worker"`
	LLM      LLMConfig      `yaml:"llm"`
	Tools    ToolsConfig    `yaml:"tools"`
	Sim      SimConfig      `yaml:"sim"`
}

// DatabaseConfig configures the PostgreSQL connection pool.
type DatabaseConfig struct {
	DSN      string `yaml:"dsn"`
	MaxConns int32  `yaml:"max_conns"`
}

// ServerConfig configures the HTTP API server.
type ServerConfig struct {
	Addr            string        `yaml:"addr"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

// WorkerConfig configures the worker poll loop and execution concurrency.
type WorkerConfig struct {
	ID             string        `yaml:"id"`
	Concurrency    int           `yaml:"concurrency"`
	PollInterval   time.Duration `yaml:"poll_interval"`
	ClaimBatchSize int           `yaml:"claim_batch_size"`
	LeaseTTL       time.Duration `yaml:"lease_ttl"`
	DrainTimeout   time.Duration `yaml:"drain_timeout"`
}

// LLMConfig configures the HTTP LLM adapter.
type LLMConfig struct {
	BaseURL string        `yaml:"base_url"`
	Timeout time.Duration `yaml:"timeout"`
}

// ToolsConfig configures the HTTP tool adapter.
type ToolsConfig struct {
	BaseURL string        `yaml:"base_url"`
	Timeout time.Duration `yaml:"timeout"`
}

// SimConfig configures simulated external services (fakellm and effects).
type SimConfig struct {
	FakeLLMAddr     string `yaml:"fakellm_addr"`
	FakeLLMFixtures string `yaml:"fakellm_fixtures"`
	EffectsAddr     string `yaml:"effects_addr"`
}

// Default returns the single source of truth for all default values.
func Default() Config {
	return Config{
		Database: DatabaseConfig{
			DSN:      "postgres://anchor:anchor_dev_password@localhost:5432/anchor?sslmode=disable",
			MaxConns: 20,
		},
		Server: ServerConfig{
			Addr:            ":8080",
			ReadTimeout:     10 * time.Second,
			WriteTimeout:    30 * time.Second,
			ShutdownTimeout: 10 * time.Second,
		},
		Worker: WorkerConfig{
			ID:             "worker-1",
			Concurrency:    16,
			PollInterval:   100 * time.Millisecond,
			ClaimBatchSize: 4,
			LeaseTTL:       5 * time.Second,
			DrainTimeout:   10 * time.Second,
		},
		LLM: LLMConfig{
			BaseURL: "http://localhost:8081",
			Timeout: 15 * time.Second,
		},
		Tools: ToolsConfig{
			BaseURL: "http://localhost:8082",
			Timeout: 15 * time.Second,
		},
		Sim: SimConfig{
			FakeLLMAddr:     ":8081",
			FakeLLMFixtures: "configs/fakellm-fixtures.json",
			EffectsAddr:     ":8082",
		},
	}
}
