package httptransport

import (
	apiv1 "github.com/HesandaLiyanage/anchor/api/v1"
	"github.com/HesandaLiyanage/anchor/internal/domain"
	"github.com/HesandaLiyanage/anchor/internal/service"
)

func toStartRunInput(req apiv1.CreateRunRequest) service.StartRunInput {
	return service.StartRunInput{
		AgentName:    req.AgentName,
		AgentVersion: req.AgentVersion,
		Input:        req.Input,
	}
}

func toRunView(r domain.Run) apiv1.RunView {
	return apiv1.RunView{
		ID:           string(r.ID),
		AgentName:    r.AgentName,
		AgentVersion: r.AgentVersion,
		Status:       string(r.Status),
		Input:        r.Input,
		Output:       r.Output,
		Error:        r.Error,
		FencingToken: r.FencingToken,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
		CompletedAt:  r.CompletedAt,
	}
}

func toJournalEntryViews(entries []domain.JournalEntry) []apiv1.JournalEntryView {
	out := make([]apiv1.JournalEntryView, 0, len(entries))
	for _, e := range entries {
		out = append(out, apiv1.JournalEntryView{
			RunID:          string(e.RunID),
			Seq:            e.Seq,
			StepName:       e.StepName,
			Kind:           string(e.Kind),
			Status:         string(e.Status),
			RequestHash:    e.RequestHash,
			IdempotencyKey: e.IdempotencyKey,
			Payload:        e.Payload,
			FencingToken:   e.FencingToken,
			CreatedAt:      e.CreatedAt,
		})
	}
	return out
}
