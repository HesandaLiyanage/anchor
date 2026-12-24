package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	apiv1 "github.com/HesandaLiyanage/anchor/api/v1"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/service"
)

type runsHandler struct {
	svc *service.RunService
}

func (h *runsHandler) createRun(w http.ResponseWriter, r *http.Request) {
	var req apiv1.CreateRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid JSON request body")
		return
	}
	if req.AgentName == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "agent_name is required")
		return
	}

	in := toStartRunInput(req)
	in.IdempotencyKey = r.Header.Get("Idempotency-Key")

	run, err := h.svc.StartRun(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toRunView(run))
}

func (h *runsHandler) getRun(w http.ResponseWriter, r *http.Request) {
	id := domain.RunID(r.PathValue("id"))
	run, err := h.svc.GetRun(r.Context(), id)
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "run not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toRunView(run))
}

func (h *runsHandler) listJournal(w http.ResponseWriter, r *http.Request) {
	id := domain.RunID(r.PathValue("id"))

	var afterSeq, limit int
	if rawAfter := r.URL.Query().Get("after_seq"); rawAfter != "" {
		n, err := strconv.Atoi(rawAfter)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "invalid_request", "after_seq must be a non-negative integer")
			return
		}
		afterSeq = n
	}
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_request", "limit must be a positive integer")
			return
		}
		limit = n
	}

	entries, nextCursor, err := h.svc.ListJournalPage(r.Context(), id, afterSeq, limit)
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "run not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, apiv1.JournalListResponse{
		Entries:    toJournalEntryViews(entries),
		NextCursor: nextCursor,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, apiv1.ErrorResponse{
		Code:    code,
		Message: msg,
	})
}
