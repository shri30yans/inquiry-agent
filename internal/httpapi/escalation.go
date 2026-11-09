package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type savedEscalationRule struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	MatchText      string  `json:"match_text"`
	AssigneeUserID *string `json:"assignee_user_id"`
	AssigneeName   string  `json:"assignee_name"`
	Priority       int     `json:"priority"`
	SLAMinutes     int     `json:"sla_minutes"`
	Enabled        bool    `json:"enabled"`
}

func (s *Server) escalationRules(w http.ResponseWriter, r *http.Request, org string) {
	items, err := s.handlingEscalations.ListRules(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	out := make([]savedEscalationRule, len(items))
	for i, x := range items {
		out[i] = savedEscalationRule{ID: x.ID, Name: x.Name, MatchText: x.MatchText, AssigneeUserID: x.AssigneeUserID, AssigneeName: x.AssigneeName, Priority: x.Priority, SLAMinutes: x.SLAMinutes, Enabled: x.Enabled}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createEscalationRule(w http.ResponseWriter, r *http.Request, org string) {
	var in handling.EscalationRuleInput
	if !decodeRequest(w, r, &in, "invalid escalation rule") {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.MatchText = strings.TrimSpace(in.MatchText)
	in.AssigneeUserID = strings.TrimSpace(in.AssigneeUserID)
	id, err := s.handlingEscalations.CreateRule(r.Context(), org, in)
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, idResponse{ID: id})
	case errors.Is(err, handling.ErrInvalidRule):
		writeError(w, http.StatusBadRequest, "provide a rule name, a phrase to match, priority from 0 to 1000, and an SLA from 0 to 10080 minutes")
	case errors.Is(err, handling.ErrInvalidAssigneeID):
		writeError(w, http.StatusBadRequest, "invalid assignee id")
	case errors.Is(err, handling.ErrAssigneeInactive):
		writeError(w, http.StatusUnprocessableEntity, "rule assignee must be an active workspace member")
	case handling.UniqueViolation(err):
		writeError(w, http.StatusConflict, "an escalation rule already uses that name")
	default:
		s.serverError(w, r, err)
	}
}

func (s *Server) deleteEscalationRule(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid escalation rule id")
		return
	}
	err := s.handlingEscalations.DeleteRule(r.Context(), org, id)
	if err == handling.ErrEscalationNotFound {
		writeError(w, http.StatusNotFound, "escalation rule not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
