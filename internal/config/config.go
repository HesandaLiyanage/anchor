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
	Chaos    ChaosConfig    `yaml:"chaos"`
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
	AuthToken       string        `yaml:"auth_token"`
	MaxBodyBytes    int64         `yaml:"max_body_bytes"`
}

// WorkerConfig configures the worker poll loop and execution concurrency.
type WorkerConfig struct {
	ID             string        `yaml:"id"`
	Mode           string        `yaml:"mode"`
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
	FakeLLMAddr      string        `yaml:"fakellm_addr"`
	FakeLLMFixtures  string        `yaml:"fakellm_fixtures"`
	EffectsAddr      string        `yaml:"effects_addr"`
	EffectsDelay     time.Duration `yaml:"effects_delay"`
	EnforceFencing   bool          `yaml:"enforce_fencing"`
	LostResponseRate float64       `yaml:"lost_response_rate"`
	FaultSeed        int64         `yaml:"fault_seed"`
}

// ChaosConfig configures the process-level chaos harness.
type ChaosConfig struct {
	Seed           int64         `yaml:"seed"`
	NumRuns        int           `yaml:"num_runs"`
	WorkerCount    int           `yaml:"worker_count"`
	KillInterval   time.Duration `yaml:"kill_interval"`
	FreezeDuration time.Duration `yaml:"freeze_duration"`
	DrainTimeout   time.Duration `yaml:"drain_timeout"`
	ServerURL      string        `yaml:"server_url"`
	FakeLLMURL     string        `yaml:"fakellm_url"`
	EffectsURL     string        `yaml:"effects_url"`
	WorkerBin      string        `yaml:"worker_bin"`
	AgentName      string        `yaml:"agent_name"`
	AgentVersion   string        `yaml:"agent_version"`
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
			AuthToken:       "",
			MaxBodyBytes:    1 << 20,
		},
		Worker: WorkerConfig{
			ID:             "worker-1",
			Mode:           "anchor",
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
			FakeLLMAddr:      ":8081",
			FakeLLMFixtures:  "configs/fakellm-fixtures.json",
			EffectsAddr:      ":8082",
			EffectsDelay:     0,
			EnforceFencing:   true,
			LostResponseRate: 0,
			FaultSeed:        42,
		},
		Chaos: ChaosConfig{
			Seed:           42,
			NumRuns:        100,
			WorkerCount:    4,
			KillInterval:   250 * time.Millisecond,
			FreezeDuration: 900 * time.Millisecond,
			DrainTimeout:   15 * time.Second,
			ServerURL:      "http://localhost:8080",
			FakeLLMURL:     "http://localhost:8081",
			EffectsURL:     "http://localhost:8082",
			WorkerBin:      "./bin/anchor-worker",
			AgentName:      "provision",
			AgentVersion:   "v1",
		},
	}
}
