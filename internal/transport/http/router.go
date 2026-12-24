package httptransport

import (
	"context"
	"net/http"

	"github.com/HesandaLiyanage/anchor/internal/observability"
	"github.com/HesandaLiyanage/anchor/internal/service"
)

// RouterOptions configures optional production hardening features on the HTTP router.
type RouterOptions struct {
	AuthToken      string
	MaxBodyBytes   int64
	ReadinessCheck func(ctx context.Context) error
	Metrics        *observability.Metrics
}

// NewRouter builds the HTTP router for the Anchor /v1 API and operational endpoints.
func NewRouter(runSvc *service.RunService, sigSvc *service.SignalService, opts ...RouterOptions) http.Handler {
	var o RouterOptions
	if len(opts) > 0 {
		o = opts[0]
	}

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	root.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if o.ReadinessCheck != nil {
			if err := o.ReadinessCheck(r.Context()); err != nil {
				writeError(w, http.StatusServiceUnavailable, "not_ready", err.Error())
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})
	if o.Metrics != nil {
		root.Handle("GET /metrics", o.Metrics.Handler())
	}

	apiMux := http.NewServeMux()
	h := &runsHandler{svc: runSvc}
	apiMux.HandleFunc("POST /v1/runs", h.createRun)
	apiMux.HandleFunc("GET /v1/runs/{id}", h.getRun)
	apiMux.HandleFunc("GET /v1/runs/{id}/journal", h.listJournal)

	if sigSvc != nil {
		sh := &signalsHandler{svc: sigSvc}
		apiMux.HandleFunc("POST /v1/runs/{id}/signals/{name}", sh.deliverSignal)
	}

	root.Handle("/v1/", withMiddleware(apiMux, o))
	return root
}
