package httptransport

import (
	"net/http"

	"github.com/HesandaLiyanage/anchor/internal/service"
)

// NewRouter builds the HTTP router for the Anchor /v1 API.
func NewRouter(runSvc *service.RunService, sigSvc *service.SignalService) http.Handler {
	mux := http.NewServeMux()
	h := &runsHandler{svc: runSvc}

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("POST /v1/runs", h.createRun)
	mux.HandleFunc("GET /v1/runs/{id}", h.getRun)
	mux.HandleFunc("GET /v1/runs/{id}/journal", h.listJournal)

	if sigSvc != nil {
		sh := &signalsHandler{svc: sigSvc}
		mux.HandleFunc("POST /v1/runs/{id}/signals/{name}", sh.deliverSignal)
	}

	return mux
}
