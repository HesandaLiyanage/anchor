package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"

	apiv1 "github.com/HesandaLiyanage/anchor/api/v1"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/service"
)

type signalsHandler struct {
	svc *service.SignalService
}

func (h *signalsHandler) deliverSignal(w http.ResponseWriter, r *http.Request) {
	runID := domain.RunID(r.PathValue("id"))
	name := r.PathValue("name")

	var req apiv1.DeliverSignalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid JSON request body")
		return
	}

	err := h.svc.DeliverSignal(r.Context(), runID, name, req.Payload)
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "run not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
