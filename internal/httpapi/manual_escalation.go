package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/handling"
)

func (s *Server) escalateConversation(w http.ResponseWriter, r *http.Request, org, conversationID string) {
	var in struct {
		Reason         string  `json:"reason"`
		AssigneeUserID *string `json:"assignee_user_id"`
		SLAMinutes     int     `json:"sla_minutes"`
	}
	if !decodeRequest(w, r, &in, "invalid escalation") {
		return
	}
	id, err := s.handlingEscalations.TakeOver(r.Context(), org, conversationID, principal(r).UserID, in.Reason, in.AssigneeUserID, in.SLAMinutes)
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, idStatusResponse{ID: id, Status: "needs_attention"})
	case errors.Is(err, handling.ErrInvalidConversationID):
		writeError(w, http.StatusBadRequest, "invalid conversation id")
	case errors.Is(err, handling.ErrInvalidTakeover):
		writeError(w, http.StatusBadRequest, "provide a reason of 1 to 500 characters and an SLA from 0 to 10080 minutes")
	case errors.Is(err, handling.ErrAssigneeInactive):
		writeError(w, http.StatusUnprocessableEntity, "assignee must be an active member of this workspace")
	case errors.Is(err, handling.ErrNoInboundMessage):
		writeError(w, http.StatusUnprocessableEntity, "conversation has no inbound message to escalate")
	case errors.Is(err, handling.ErrConversationNotFound):
		writeError(w, http.StatusNotFound, "conversation not found")
	default:
		s.serverError(w, r, err)
	}
}
