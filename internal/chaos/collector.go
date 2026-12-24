package chaos

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	apiv1 "github.com/HesandaLiyanage/anchor/api/v1"
	"github.com/HesandaLiyanage/anchor/client"
	"github.com/HesandaLiyanage/anchor/internal/config"
)

type fakeLLMStats struct {
	TotalCalls    int `json:"total_calls"`
	TotalTokens   int `json:"total_tokens"`
	RespentCalls  int `json:"respent_calls"`
	RespentTokens int `json:"respent_tokens"`
}

type effectsStats struct {
	TotalEffects     int `json:"total_effects"`
	UniqueEffects    int `json:"unique_effects"`
	DuplicateEffects int `json:"duplicate_effects"`
	FencedRejections int `json:"fenced_rejections"`
}

// Runner drives a full chaos workload against an Anchor stack and collects ground-truth metrics.
type Runner struct {
	cfg        config.ChaosConfig
	mode       string
	apiClient  *client.Client
	supervisor *Supervisor
	httpClient *http.Client
	logger     *slog.Logger
}

// NewRunner creates a chaos Runner wired with public client and worker supervisor.
func NewRunner(cfg config.ChaosConfig, mode string, apiClient *client.Client, supervisor *Supervisor, logger *slog.Logger) *Runner {
	if logger == nil {
		logger = slog.Default()
	}
	if mode == "" {
		mode = "anchor"
	}
	return &Runner{
		cfg:        cfg,
		mode:       mode,
		apiClient:  apiClient,
		supervisor: supervisor,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		logger:     logger,
	}
}

// Run executes the seeded chaos experiment and returns the ground-truth Report and Schedule.
func (r *Runner) Run(ctx context.Context) (Report, Schedule, error) {
	started := time.Now()

	if err := r.postReset(ctx, r.cfg.FakeLLMURL); err != nil {
		return Report{}, Schedule{}, fmt.Errorf("reset fakellm: %w", err)
	}
	if err := r.postReset(ctx, r.cfg.EffectsURL); err != nil {
		return Report{}, Schedule{}, fmt.Errorf("reset effects: %w", err)
	}

	if err := r.supervisor.Start(); err != nil {
		return Report{}, Schedule{}, fmt.Errorf("start workers: %w", err)
	}
	defer r.supervisor.Stop()

	sched := GenerateSchedule(r.cfg.Seed, r.cfg.WorkerCount, r.cfg.KillInterval, r.cfg.FreezeDuration, max(r.cfg.NumRuns, 20))

	faultCtx, cancelFaults := context.WithCancel(ctx)
	var faultsInjected atomic.Int64
	faultDone := make(chan struct{})
	go func() {
		defer close(faultDone)
		n := r.supervisor.RunFaults(faultCtx, sched)
		faultsInjected.Store(int64(n))
	}()

	runIDs, err := r.enqueueRuns(ctx)
	if err != nil {
		cancelFaults()
		<-faultDone
		return Report{}, sched, err
	}

	drainDeadline := time.Now().Add(r.cfg.DrainTimeout)
	faultStopAt := time.Now().Add(r.cfg.DrainTimeout / 2)

	finalViews := make(map[string]apiv1.RunView, len(runIDs))
	for time.Now().Before(drainDeadline) {
		if time.Now().After(faultStopAt) {
			cancelFaults()
		}
		allDone := true
		for _, id := range runIDs {
			if isTerminalStatus(finalViews[id].Status) {
				continue
			}
			view, err := r.apiClient.GetRun(ctx, id)
			if err != nil {
				allDone = false
				continue
			}
			finalViews[id] = view
			if !isTerminalStatus(view.Status) {
				allDone = false
			}
		}
		if allDone {
			break
		}
		select {
		case <-ctx.Done():
			cancelFaults()
			<-faultDone
			return Report{}, sched, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}

	cancelFaults()
	<-faultDone

	var llmStats fakeLLMStats
	if err := r.getJSON(ctx, r.cfg.FakeLLMURL+"/stats", &llmStats); err != nil {
		return Report{}, sched, fmt.Errorf("fetch fakellm stats: %w", err)
	}
	var fxStats effectsStats
	if err := r.getJSON(ctx, r.cfg.EffectsURL+"/stats", &fxStats); err != nil {
		return Report{}, sched, fmt.Errorf("fetch effects stats: %w", err)
	}

	elapsed := time.Since(started)
	rep := Report{
		Mode:             r.mode,
		Seed:             r.cfg.Seed,
		RunsTotal:        len(runIDs),
		TotalEffects:     fxStats.TotalEffects,
		UniqueEffects:    fxStats.UniqueEffects,
		DuplicateEffects: fxStats.DuplicateEffects,
		FencedRejections: fxStats.FencedRejections,
		LLMCalls:         llmStats.TotalCalls,
		LLMTokensTotal:   llmStats.TotalTokens,
		LLMRespentCalls:  llmStats.RespentCalls,
		LLMRespentTokens: llmStats.RespentTokens,
		FaultsInjected:   int(faultsInjected.Load()),
		Duration:         elapsed,
	}

	var recoveryLatenciesMs []float64
	for _, id := range runIDs {
		v := finalViews[id]
		switch v.Status {
		case "COMPLETED":
			rep.RunsCompleted++
			if v.FencingToken > 1 && v.CompletedAt != nil {
				rep.RecoveredRuns++
				recoveryLatenciesMs = append(recoveryLatenciesMs, float64(v.CompletedAt.Sub(v.CreatedAt).Milliseconds()))
			}
		case "FAILED":
			rep.RunsFailed++
		case "NEEDS_ATTENTION":
			rep.RunsNeedsAttention++
		default:
			rep.RunsLost++
		}
	}

	if len(recoveryLatenciesMs) > 0 {
		sort.Float64s(recoveryLatenciesMs)
		rep.RecoveryP50Ms = percentile(recoveryLatenciesMs, 50)
		rep.RecoveryP99Ms = percentile(recoveryLatenciesMs, 99)
	}
	if elapsed.Seconds() > 0 {
		rep.ThroughputRunsPerSec = float64(rep.RunsCompleted) / elapsed.Seconds()
	}

	return rep, sched, nil
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil((p/100.0)*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func (r *Runner) enqueueRuns(ctx context.Context) ([]string, error) {
	runIDs := make([]string, r.cfg.NumRuns)
	var (
		wg       sync.WaitGroup
		firstErr error
		errOnce  sync.Once
	)
	sem := make(chan struct{}, 32)

	for i := 0; i < r.cfg.NumRuns; i++ {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int) {
			defer wg.Done()
			defer func() { <-sem }()

			input := fmt.Sprintf(`{"team":"chaos-%d","environment":"staging","owner_email":"chaos@example.com"}`, idx)
			view, err := r.apiClient.CreateRun(ctx, apiv1.CreateRunRequest{
				AgentName:    r.cfg.AgentName,
				AgentVersion: r.cfg.AgentVersion,
				Input:        json.RawMessage(input),
			})
			if err != nil {
				errOnce.Do(func() { firstErr = fmt.Errorf("enqueue run %d: %w", idx, err) })
				return
			}
			runIDs[idx] = view.ID
		}(i)
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return runIDs, nil
}

func (r *Runner) postReset(ctx context.Context, baseURL string) error {
	endpoint := strings.TrimRight(baseURL, "/") + "/reset"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("POST %s returned status %d", endpoint, resp.StatusCode)
	}
	return nil
}

func (r *Runner) getJSON(ctx context.Context, url string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s returned status %d", url, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

func isTerminalStatus(s string) bool {
	return s == "COMPLETED" || s == "FAILED" || s == "NEEDS_ATTENTION"
}
