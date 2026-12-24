package e2e_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/HesandaLiyanage/anchor/client"
)

// FakeLLMStats mirrors the public JSON stats returned by anchor-fakellm.
type FakeLLMStats struct {
	TotalCalls    int `json:"total_calls"`
	TotalTokens   int `json:"total_tokens"`
	RespentCalls  int `json:"respent_calls"`
	RespentTokens int `json:"respent_tokens"`
}

// EffectsStats mirrors the public JSON stats returned by anchor-effects.
type EffectsStats struct {
	TotalEffects     int `json:"total_effects"`
	UniqueEffects    int `json:"unique_effects"`
	DuplicateEffects int `json:"duplicate_effects"`
	FencedRejections int `json:"fenced_rejections"`
}

// HarnessOptions tunes the E2E stack for specific scenarios.
type HarnessOptions struct {
	WorkerCount      int
	EffectsDelay     time.Duration
	LostResponseRate float64
	AuthToken        string
}

// Harness manages a real end-to-end Anchor stack running as separate OS processes.
type Harness struct {
	Client     *client.Client
	FakeLLMURL string
	EffectsURL string
	ServerURL  string
	DSN        string
	BinDir     string
	BaseEnv    []string
}

// StartHarness builds all Anchor binaries and starts a default stack with workerCount workers.
func StartHarness(t *testing.T, workerCount int) *Harness {
	t.Helper()
	return StartHarnessWithOptions(t, HarnessOptions{WorkerCount: workerCount})
}

// StartHarnessWithOptions builds all Anchor binaries, starts PostgreSQL via testcontainers,
// launches fakellm, effects, server, and WorkerCount worker processes, and waits for readiness.
func StartHarnessWithOptions(t *testing.T, opts HarnessOptions) *Harness {
	t.Helper()

	repoRoot := findRepoRoot(t)
	binDir := t.TempDir()

	buildBinary(t, repoRoot, filepath.Join(binDir, "anchor-fakellm"), "./cmd/anchor-fakellm")
	buildBinary(t, repoRoot, filepath.Join(binDir, "anchor-effects"), "./cmd/anchor-effects")
	buildBinary(t, repoRoot, filepath.Join(binDir, "anchor-server"), "./cmd/anchor-server")
	buildBinary(t, repoRoot, filepath.Join(binDir, "anchor-worker"), "./cmd/anchor-worker")
	buildBinary(t, repoRoot, filepath.Join(binDir, "anchor-chaos"), "./cmd/anchor-chaos")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	ctr, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("anchor_e2e"),
		tcpostgres.WithUsername("anchor"),
		tcpostgres.WithPassword("anchor_e2e"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		_ = ctr.Terminate(context.Background())
	})

	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string: %v", err)
	}

	fakellmPort := freePort(t)
	effectsPort := freePort(t)
	serverPort := freePort(t)

	fakellmURL := fmt.Sprintf("http://127.0.0.1:%d", fakellmPort)
	effectsURL := fmt.Sprintf("http://127.0.0.1:%d", effectsPort)
	serverURL := fmt.Sprintf("http://127.0.0.1:%d", serverPort)

	baseEnv := append(os.Environ(),
		"ANCHOR_DB_DSN="+dsn,
		fmt.Sprintf("ANCHOR_SIM_FAKELLM_ADDR=127.0.0.1:%d", fakellmPort),
		"ANCHOR_SIM_FAKELLM_FIXTURES="+filepath.Join(repoRoot, "configs", "fakellm-fixtures.json"),
		fmt.Sprintf("ANCHOR_SIM_EFFECTS_ADDR=127.0.0.1:%d", effectsPort),
		"ANCHOR_SIM_EFFECTS_DELAY="+opts.EffectsDelay.String(),
		fmt.Sprintf("ANCHOR_SIM_LOST_RESPONSE_RATE=%g", opts.LostResponseRate),
		fmt.Sprintf("ANCHOR_SERVER_ADDR=127.0.0.1:%d", serverPort),
		"ANCHOR_SERVER_AUTH_TOKEN="+opts.AuthToken,
		"ANCHOR_LLM_BASE_URL="+fakellmURL,
		"ANCHOR_TOOLS_BASE_URL="+effectsURL,
		"ANCHOR_WORKER_POLL_INTERVAL=50ms",
	)

	startProcess(t, filepath.Join(binDir, "anchor-fakellm"), baseEnv)
	waitHTTPReady(t, fakellmURL+"/healthz", 15*time.Second)

	startProcess(t, filepath.Join(binDir, "anchor-effects"), baseEnv)
	waitHTTPReady(t, effectsURL+"/healthz", 15*time.Second)

	startProcess(t, filepath.Join(binDir, "anchor-server"), baseEnv)
	waitHTTPReady(t, serverURL+"/healthz", 15*time.Second)

	for i := 0; i < opts.WorkerCount; i++ {
		workerEnv := append([]string{}, baseEnv...)
		workerEnv = append(workerEnv, fmt.Sprintf("ANCHOR_WORKER_ID=e2e-worker-%d", i+1))
		startProcess(t, filepath.Join(binDir, "anchor-worker"), workerEnv)
	}

	return &Harness{
		Client:     client.New(serverURL, 10*time.Second),
		FakeLLMURL: fakellmURL,
		EffectsURL: effectsURL,
		ServerURL:  serverURL,
		DSN:        dsn,
		BinDir:     binDir,
		BaseEnv:    baseEnv,
	}
}

// GetFakeLLMStats fetches current token accounting counters from anchor-fakellm.
func (h *Harness) GetFakeLLMStats(t *testing.T) FakeLLMStats {
	t.Helper()
	var stats FakeLLMStats
	getJSON(t, h.FakeLLMURL+"/stats", &stats)
	return stats
}

// GetEffectsStats fetches current ground-truth side-effect counters from anchor-effects.
func (h *Harness) GetEffectsStats(t *testing.T) EffectsStats {
	t.Helper()
	var stats EffectsStats
	getJSON(t, h.EffectsURL+"/stats", &stats)
	return stats
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate go.mod")
		}
		dir = parent
	}
}

func buildBinary(t *testing.T, repoRoot, outPath, pkg string) {
	t.Helper()
	cmd := exec.Command("go", "build", "-o", outPath, pkg)
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", pkg, err, string(out))
	}
}

func startProcess(t *testing.T, binPath string, env []string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(binPath)
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", binPath, err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	})
	return cmd
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate free port: %v", err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port
}

func waitHTTPReady(t *testing.T, url string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url) //nolint:gosec // local test harness URL
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("service at %s did not become ready within %v", url, timeout)
}

func getJSON(t *testing.T, url string, dst any) {
	t.Helper()
	resp, err := http.Get(url) //nolint:gosec // local test harness URL
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s returned status %d", url, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
}
