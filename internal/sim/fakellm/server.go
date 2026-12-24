package fakellm

import (
	"encoding/json"
	"net/http"
)

// CompleteRequest is the wire payload accepted by POST /v1/complete.
type CompleteRequest struct {
	RunID    string `json:"run_id"`
	StepName string `json:"step_name"`
	Prompt   string `json:"prompt"`
}

// CompleteResponse is the wire payload returned by POST /v1/complete.
type CompleteResponse struct {
	Output           json.RawMessage `json:"output"`
	PromptTokens     int             `json:"prompt_tokens"`
	CompletionTokens int             `json:"completion_tokens"`
}

// Server exposes the simulated LLM HTTP service.
type Server struct {
	responder *Responder
	ledger    *Ledger
	mux       *http.ServeMux
}

// NewServer constructs a fakellm HTTP Server with the given Responder and Ledger.
func NewServer(responder *Responder, ledger *Ledger) *Server {
	s := &Server{
		responder: responder,
		ledger:    ledger,
		mux:       http.NewServeMux(),
	}
	s.mux.HandleFunc("POST /v1/complete", s.handleComplete)
	s.mux.HandleFunc("GET /stats", s.handleStats)
	s.mux.HandleFunc("POST /reset", s.handleReset)
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	return s
}

// Handler returns the http.Handler for the server.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleComplete(w http.ResponseWriter, r *http.Request) {
	var req CompleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	resp := s.responder.Respond(req.StepName)
	s.ledger.Record(req.RunID, req.StepName, resp.PromptTokens, resp.CompletionTokens)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(CompleteResponse(resp))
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
