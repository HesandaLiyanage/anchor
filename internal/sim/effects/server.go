package effects

import (
	"encoding/json"
	"io"
	"net/http"

	toolproto "github.com/HesandaLiyanage/anchor/api/toolproto/v1"
)

// ToolResponse is the wire payload returned by POST /v1/tools/{tool}.
type ToolResponse struct {
	Tool           string          `json:"tool"`
	IdempotencyKey string          `json:"idempotency_key"`
	Status         string          `json:"status"`
	Echo           json.RawMessage `json:"echo"`
}

// Server is the ground-truth simulated external tool service.
type Server struct {
	ledger *Ledger
	mux    *http.ServeMux
}

// NewServer constructs an effects HTTP Server backed by the given Ledger.
func NewServer(ledger *Ledger) *Server {
	s := &Server{
		ledger: ledger,
		mux:    http.NewServeMux(),
	}
	s.mux.HandleFunc("POST /v1/tools/{tool}", s.handleInvoke)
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

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed reading body", http.StatusBadRequest)
		return
	}
	if len(body) == 0 {
		body = []byte(`{}`)
	}

	s.ledger.RecordApplied(runID, stepName)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ToolResponse{
		Tool:           toolName,
		IdempotencyKey: idempotencyKey,
		Status:         "applied",
		Echo:           json.RawMessage(body),
	})
}

func (s *Server) handleStats(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.ledger.Snapshot())
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	s.ledger.Reset()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
