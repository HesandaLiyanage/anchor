package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

// Load builds a Config starting from Default(), overlays an optional YAML file,
// applies ANCHOR_* environment overrides, and validates the final result.
func Load(path string, getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	cfg := Default()

	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("read config file %q: %w", path, err)
		}
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return Config{}, fmt.Errorf("parse config file %q: %w", path, err)
		}
	}

	if err := applyEnv(&cfg, getenv); err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func applyEnv(cfg *Config, getenv func(string) string) error {
	setString(&cfg.Database.DSN, getenv("ANCHOR_DB_DSN"))
	if err := setInt32(&cfg.Database.MaxConns, "ANCHOR_DB_MAX_CONNS", getenv("ANCHOR_DB_MAX_CONNS")); err != nil {
		return err
	}

	setString(&cfg.Server.Addr, getenv("ANCHOR_SERVER_ADDR"))
	if err := setDuration(&cfg.Server.ReadTimeout, "ANCHOR_SERVER_READ_TIMEOUT", getenv("ANCHOR_SERVER_READ_TIMEOUT")); err != nil {
		return err
	}
	if err := setDuration(&cfg.Server.WriteTimeout, "ANCHOR_SERVER_WRITE_TIMEOUT", getenv("ANCHOR_SERVER_WRITE_TIMEOUT")); err != nil {
		return err
	}
	if err := setDuration(&cfg.Server.ShutdownTimeout, "ANCHOR_SERVER_SHUTDOWN_TIMEOUT", getenv("ANCHOR_SERVER_SHUTDOWN_TIMEOUT")); err != nil {
		return err
	}
	setString(&cfg.Server.AuthToken, getenv("ANCHOR_SERVER_AUTH_TOKEN"))
	if err := setInt64(&cfg.Server.MaxBodyBytes, "ANCHOR_SERVER_MAX_BODY_BYTES", getenv("ANCHOR_SERVER_MAX_BODY_BYTES")); err != nil {
		return err
	}

	setString(&cfg.Worker.ID, getenv("ANCHOR_WORKER_ID"))
	setString(&cfg.Worker.Mode, getenv("ANCHOR_WORKER_MODE"))
	if err := setInt(&cfg.Worker.Concurrency, "ANCHOR_WORKER_CONCURRENCY", getenv("ANCHOR_WORKER_CONCURRENCY")); err != nil {
		return err
	}
	if err := setDuration(&cfg.Worker.PollInterval, "ANCHOR_WORKER_POLL_INTERVAL", getenv("ANCHOR_WORKER_POLL_INTERVAL")); err != nil {
		return err
	}
	if err := setInt(&cfg.Worker.ClaimBatchSize, "ANCHOR_WORKER_CLAIM_BATCH_SIZE", getenv("ANCHOR_WORKER_CLAIM_BATCH_SIZE")); err != nil {
		return err
	}
	if err := setDuration(&cfg.Worker.LeaseTTL, "ANCHOR_WORKER_LEASE_TTL", getenv("ANCHOR_WORKER_LEASE_TTL")); err != nil {
		return err
	}
	if err := setDuration(&cfg.Worker.DrainTimeout, "ANCHOR_WORKER_DRAIN_TIMEOUT", getenv("ANCHOR_WORKER_DRAIN_TIMEOUT")); err != nil {
		return err
	}

	setString(&cfg.LLM.BaseURL, getenv("ANCHOR_LLM_BASE_URL"))
	if err := setDuration(&cfg.LLM.Timeout, "ANCHOR_LLM_TIMEOUT", getenv("ANCHOR_LLM_TIMEOUT")); err != nil {
		return err
	}

	setString(&cfg.Tools.BaseURL, getenv("ANCHOR_TOOLS_BASE_URL"))
	if err := setDuration(&cfg.Tools.Timeout, "ANCHOR_TOOLS_TIMEOUT", getenv("ANCHOR_TOOLS_TIMEOUT")); err != nil {
		return err
	}

	setString(&cfg.Sim.FakeLLMAddr, getenv("ANCHOR_SIM_FAKELLM_ADDR"))
	setString(&cfg.Sim.FakeLLMFixtures, getenv("ANCHOR_SIM_FAKELLM_FIXTURES"))
	setString(&cfg.Sim.EffectsAddr, getenv("ANCHOR_SIM_EFFECTS_ADDR"))
	if err := setDuration(&cfg.Sim.EffectsDelay, "ANCHOR_SIM_EFFECTS_DELAY", getenv("ANCHOR_SIM_EFFECTS_DELAY")); err != nil {
		return err
	}
	if err := setBool(&cfg.Sim.EnforceFencing, "ANCHOR_SIM_ENFORCE_FENCING", getenv("ANCHOR_SIM_ENFORCE_FENCING")); err != nil {
		return err
	}
	if err := setFloat64(&cfg.Sim.LostResponseRate, "ANCHOR_SIM_LOST_RESPONSE_RATE", getenv("ANCHOR_SIM_LOST_RESPONSE_RATE")); err != nil {
		return err
	}
	if err := setInt64(&cfg.Sim.FaultSeed, "ANCHOR_SIM_FAULT_SEED", getenv("ANCHOR_SIM_FAULT_SEED")); err != nil {
		return err
	}

	if err := setInt64(&cfg.Chaos.Seed, "ANCHOR_CHAOS_SEED", getenv("ANCHOR_CHAOS_SEED")); err != nil {
		return err
	}
	if err := setInt(&cfg.Chaos.NumRuns, "ANCHOR_CHAOS_NUM_RUNS", getenv("ANCHOR_CHAOS_NUM_RUNS")); err != nil {
		return err
	}
	if err := setInt(&cfg.Chaos.WorkerCount, "ANCHOR_CHAOS_WORKER_COUNT", getenv("ANCHOR_CHAOS_WORKER_COUNT")); err != nil {
		return err
	}
	if err := setDuration(&cfg.Chaos.KillInterval, "ANCHOR_CHAOS_KILL_INTERVAL", getenv("ANCHOR_CHAOS_KILL_INTERVAL")); err != nil {
		return err
	}
	if err := setDuration(&cfg.Chaos.FreezeDuration, "ANCHOR_CHAOS_FREEZE_DURATION", getenv("ANCHOR_CHAOS_FREEZE_DURATION")); err != nil {
		return err
	}
	if err := setDuration(&cfg.Chaos.DrainTimeout, "ANCHOR_CHAOS_DRAIN_TIMEOUT", getenv("ANCHOR_CHAOS_DRAIN_TIMEOUT")); err != nil {
		return err
	}
	setString(&cfg.Chaos.ServerURL, getenv("ANCHOR_CHAOS_SERVER_URL"))
	setString(&cfg.Chaos.FakeLLMURL, getenv("ANCHOR_CHAOS_FAKELLM_URL"))
	setString(&cfg.Chaos.EffectsURL, getenv("ANCHOR_CHAOS_EFFECTS_URL"))
	setString(&cfg.Chaos.WorkerBin, getenv("ANCHOR_CHAOS_WORKER_BIN"))
	setString(&cfg.Chaos.AgentName, getenv("ANCHOR_CHAOS_AGENT_NAME"))
	setString(&cfg.Chaos.AgentVersion, getenv("ANCHOR_CHAOS_AGENT_VERSION"))

	return nil
}

func setString(dst *string, val string) {
	if val != "" {
		*dst = val
	}
}

func setInt(dst *int, name, val string) error {
	if val == "" {
		return nil
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		return fmt.Errorf("invalid %s=%q: %w", name, val, err)
	}
	*dst = n
	return nil
}

func setInt32(dst *int32, name, val string) error {
	if val == "" {
		return nil
	}
	n, err := strconv.ParseInt(val, 10, 32)
	if err != nil {
		return fmt.Errorf("invalid %s=%q: %w", name, val, err)
	}
	*dst = int32(n)
	return nil
}

func setInt64(dst *int64, name, val string) error {
	if val == "" {
		return nil
	}
	n, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid %s=%q: %w", name, val, err)
	}
	*dst = n
	return nil
}

func setDuration(dst *time.Duration, name, val string) error {
	if val == "" {
		return nil
	}
	d, err := time.ParseDuration(val)
	if err != nil {
		return fmt.Errorf("invalid %s=%q: %w", name, val, err)
	}
	*dst = d
	return nil
}

func setBool(dst *bool, name, val string) error {
	if val == "" {
		return nil
	}
	b, err := strconv.ParseBool(val)
	if err != nil {
		return fmt.Errorf("invalid %s=%q: %w", name, val, err)
	}
	*dst = b
	return nil
}

func setFloat64(dst *float64, name, val string) error {
	if val == "" {
		return nil
	}
	f, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return fmt.Errorf("invalid %s=%q: %w", name, val, err)
	}
	*dst = f
	return nil
}
