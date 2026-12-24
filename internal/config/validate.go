package config

import (
	"errors"
	"fmt"
	"net/url"
)

// Validate checks that all required configuration fields are well-formed.
func (c Config) Validate() error {
	var errs []error

	if c.Database.DSN == "" {
		errs = append(errs, errors.New("database.dsn must not be empty"))
	}
	if c.Database.MaxConns <= 0 {
		errs = append(errs, fmt.Errorf("database.max_conns must be > 0, got %d", c.Database.MaxConns))
	}

	if c.Server.Addr == "" {
		errs = append(errs, errors.New("server.addr must not be empty"))
	}
	if c.Server.ReadTimeout <= 0 {
		errs = append(errs, errors.New("server.read_timeout must be > 0"))
	}
	if c.Server.WriteTimeout <= 0 {
		errs = append(errs, errors.New("server.write_timeout must be > 0"))
	}
	if c.Server.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("server.shutdown_timeout must be > 0"))
	}

	if c.Worker.ID == "" {
		errs = append(errs, errors.New("worker.id must not be empty"))
	}
	switch c.Worker.Mode {
	case "", "naive", "checkpoint", "anchor-unfenced", "anchor":
	default:
		errs = append(errs, fmt.Errorf("worker.mode must be naive|checkpoint|anchor-unfenced|anchor, got %q", c.Worker.Mode))
	}
	if c.Worker.Concurrency <= 0 {
		errs = append(errs, fmt.Errorf("worker.concurrency must be > 0, got %d", c.Worker.Concurrency))
	}
	if c.Worker.PollInterval <= 0 {
		errs = append(errs, errors.New("worker.poll_interval must be > 0"))
	}
	if c.Worker.ClaimBatchSize <= 0 {
		errs = append(errs, fmt.Errorf("worker.claim_batch_size must be > 0, got %d", c.Worker.ClaimBatchSize))
	}
	if c.Worker.LeaseTTL <= 0 {
		errs = append(errs, errors.New("worker.lease_ttl must be > 0"))
	}
	if c.Worker.DrainTimeout <= 0 {
		errs = append(errs, errors.New("worker.drain_timeout must be > 0"))
	}

	if err := validateHTTPURL("llm.base_url", c.LLM.BaseURL); err != nil {
		errs = append(errs, err)
	}
	if c.LLM.Timeout <= 0 {
		errs = append(errs, errors.New("llm.timeout must be > 0"))
	}

	if err := validateHTTPURL("tools.base_url", c.Tools.BaseURL); err != nil {
		errs = append(errs, err)
	}
	if c.Tools.Timeout <= 0 {
		errs = append(errs, errors.New("tools.timeout must be > 0"))
	}
	if c.Sim.EffectsDelay < 0 {
		errs = append(errs, errors.New("sim.effects_delay must be >= 0"))
	}

	if c.Chaos.NumRuns <= 0 {
		errs = append(errs, fmt.Errorf("chaos.num_runs must be > 0, got %d", c.Chaos.NumRuns))
	}
	if c.Chaos.WorkerCount <= 0 {
		errs = append(errs, fmt.Errorf("chaos.worker_count must be > 0, got %d", c.Chaos.WorkerCount))
	}
	if c.Chaos.DrainTimeout <= 0 {
		errs = append(errs, errors.New("chaos.drain_timeout must be > 0"))
	}

	return errors.Join(errs...)
}

func validateHTTPURL(field, raw string) error {
	if raw == "" {
		return fmt.Errorf("%s must not be empty", field)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s must be a valid http/https URL, got %q", field, raw)
	}
	return nil
}
