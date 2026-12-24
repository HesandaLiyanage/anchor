package effects

import (
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"time"

	toolproto "github.com/HesandaLiyanage/anchor/api/toolproto/v1"
)

// Options configures optional simulated behavior on the effects server.
type Options struct {
	Delay            time.Duration
	EnforceFencing   bool
	LostResponseRate float64
	FaultSeed        int64
}

// ToolResponse is the wire payload returned by POST /v1/tools/{tool} and GET /v1/tools/{tool}/effects/{key}.
type ToolResponse struct {
	Tool           string          `json:"tool"`
	IdempotencyKey string          `json:"idempotency_key"`
	Status         string          `json:"status"`
	Echo           json.RawMessage `json:"echo"`
}

// Server is the ground-truth simulated external tool service.
type Server struct {
	ledger *Ledger
	fence  *FenceGuard
	opts   Options
	mux    *http.ServeMux

	mu        sync.Mutex
	responses map[string]ToolResponse
	rng       *rand.Rand
}

// NewServer constructs an effects HTTP Server backed by the given Ledger.
func NewServer(ledger *Ledger, opts ...Options) *Server {
	o := Options{EnforceFencing: true, FaultSeed: 42}
	if len(opts) > 0 {
		o = opts[0]
		if o.FaultSeed == 0 {
			o.FaultSeed = 42
		}
	}
	s := &Server{
		ledger:    ledger,
		fence:     NewFenceGuard(),
		opts:      o,
		mux:       http.NewServeMux(),
		responses: make(map[string]ToolResponse),
		rng:       rand.New(rand.NewPCG(uint64(o.FaultSeed), uint64(o.FaultSeed)^0x517cc1b727220a95)), //nolint:gosec // seeded chaos fault generator
	}
	s.mux.HandleFunc("POST /v1/tools/{tool}", s.handleInvoke)
	s.mux.HandleFunc("GET /v1/tools/{tool}/effects/{key}", s.handleQuery)
	s.mux.HandleFunc("GET /stats", s.handleStats)
	s.mux.HandleFunc("POST /reset", s.handleReset)
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	return s
}

// Handler returns the http.Handler for the server.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleInvoke(w http.ResponseWriter, r *http.Request) {
	toolName := r.PathValue("tool")
	runID := r.Header.Get(toolproto.HeaderRunID)
	stepName := r.Header.Get(toolproto.HeaderStepName)
	idempotencyKey := r.Header.Get(toolproto.HeaderIdempotencyKey)
	toolMode := r.Header.Get(toolproto.HeaderToolMode)

	var token int64
	if rawTok := r.Header.Get(toolproto.HeaderFencingToken); rawTok != "" {
		parsed, err := strconv.ParseInt(rawTok, 10, 64)
		if err != nil {
			http.Error(w, "invalid fencing token header", http.StatusBadRequest)
			return
		}
		token = parsed
	}

	if s.opts.EnforceFencing && !s.fence.CheckAndAdvance(runID, token) {
		s.ledger.RecordFencedRejection()
		http.Error(w, "stale fencing token", http.StatusPreconditionFailed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed reading body", http.StatusBadRequest)
		return
	}
	if len(body) == 0 {
		body = []byte(`{}`)
	}

	// Idempotent tools natively deduplicate on Idempotency-Key without re-applying the effect.
	// Queryable and Unsafe tools intentionally do NOT deduplicate on POST, so Anchor must
	// protect them via the Intent -> Query -> Result protocol (D5).
	if toolMode == "idempotent" && idempotencyKey != "" {
		s.mu.Lock()
		existing, ok := s.responses[idempotencyKey]
		s.mu.Unlock()
		if ok {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(existing)
			return
		}
	}

	if s.opts.Delay > 0 {
		select {
		case <-time.After(s.opts.Delay):
		case <-r.Context().Done():
			return
		}
	}

	// Re-check fencing right before applying the side effect (catches zombies woken mid-call).
	if s.opts.EnforceFencing && !s.fence.CheckAndAdvance(runID, token) {
		s.ledger.RecordFencedRejection()
		http.Error(w, "stale fencing token", http.StatusPreconditionFailed)
		return
	}

	resp := ToolResponse{
		Tool:           toolName,
		IdempotencyKey: idempotencyKey,
		Status:         "applied",
		Echo:           json.RawMessage(body),
	}

	s.mu.Lock()
	if toolMode == "idempotent" && idempotencyKey != "" {
		if existing, ok := s.responses[idempotencyKey]; ok {
			s.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(existing)
			return
		}
	}
	s.ledger.RecordApplied(runID, stepName)
	if idempotencyKey != "" {
		s.responses[idempotencyKey] = resp
	}
	dropResponse := s.opts.LostResponseRate > 0 && s.rng.Float64() < s.opts.LostResponseRate
	s.mu.Unlock()

	if dropResponse {
		// Effect WAS applied above, but caller receives an error (classic lost-response fault).
		http.Error(w, "simulated lost response after apply", http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	s.mu.Lock()
	resp, ok := s.responses[key]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleStats(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.ledger.Snapshot())
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	s.responses = make(map[string]ToolResponse)
	s.mu.Unlock()
	s.ledger.Reset()
	s.fence.Reset()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
