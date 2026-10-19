package httpapi

import (
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type agentResponse struct {
	Revision            int64                       `json:"revision"`
	ActiveVersion       int64                       `json:"active_version"`
	ID                  string                      `json:"id"`
	Name                string                      `json:"name"`
	Instructions        string                      `json:"instructions"`
	SafetyRules         string                      `json:"safety_rules"`
	QualificationFields []agents.QualificationField `json:"qualification_fields"`
	Configured          bool                        `json:"configured"`
}

type agentInput struct {
	ExpectedRevision    int64                       `json:"expected_revision"`
	Name                string                      `json:"name"`
	Instructions        string                      `json:"instructions"`
	SafetyRules         string                      `json:"safety_rules"`
	QualificationFields []agents.QualificationField `json:"qualification_fields"`
}

func (s *Server) agents(w http.ResponseWriter, r *http.Request, org string) {
	states, err := s.agentManager.List(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	out := make([]agentResponse, 0, len(states))
	for _, state := range states {
		out = append(out, agentResponseFrom(state, s.cfg.LLM.Configured()))
	}
	role, ok := principal(r).RoleIn(org)
	writeJSON(w, http.StatusOK, struct {
		Agents     []agentResponse `json:"agents"`
		Configured bool            `json:"configured"`
		CanManage  bool            `json:"can_manage"`
	}{out, s.cfg.LLM.Configured(), ok && role.IsAdmin()})
}

func (s *Server) agent(w http.ResponseWriter, r *http.Request, org, agentID string) {
	if ids.Validate(agentID) != nil {
		writeError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	state, err := s.agentManager.Get(r.Context(), org, agentID)
	if err != nil {
		if db.IsNotFound(err) {
			writeError(w, http.StatusNotFound, "agent not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentResponseFrom(state, s.cfg.LLM.Configured()))
}

func (s *Server) createAgent(w http.ResponseWriter, r *http.Request, org string) {
	var in agentInput
	if !decodeRequest(w, r, &in, "invalid agent") {
		return
	}
	state, err := s.agentManager.Create(r.Context(), org, principal(r).UserID, in.Name, in.Instructions, in.SafetyRules, in.QualificationFields)
	if err != nil {
		if err == agents.ErrInvalidAgentName || err == agents.ErrInvalidAgentGuidance || err == agents.ErrInvalidAgentSafety || err == agents.ErrInvalidQualificationFields {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "an Agent with this name already exists in this workspace")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, agentResponseFrom(state, s.cfg.LLM.Configured()))
}

func (s *Server) updateAgent(w http.ResponseWriter, r *http.Request, org, agentID string) {
	if ids.Validate(agentID) != nil {
		writeError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	var in agentInput
	if !decodeRequest(w, r, &in, "invalid agent") {
		return
	}
	if in.ExpectedRevision < 1 {
		writeError(w, http.StatusBadRequest, "expected_revision is required when updating an AI agent")
		return
	}
	state, err := s.agentManager.Update(r.Context(), org, agentID, principal(r).UserID, in.ExpectedRevision, in.Name, in.Instructions, in.SafetyRules, in.QualificationFields)
	if err != nil {
		if err == agents.ErrInvalidAgentName || err == agents.ErrInvalidAgentGuidance || err == agents.ErrInvalidAgentSafety || err == agents.ErrInvalidQualificationFields {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err == agents.ErrAgentRevisionConflict {
			writeError(w, http.StatusConflict, "This AI agent changed while you were editing. Reload it before saving your changes.")
			return
		}
		if db.IsNotFound(err) {
			writeError(w, http.StatusNotFound, "agent not found")
			return
		}
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "an Agent with this name already exists in this workspace")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, agentResponseFrom(state, s.cfg.LLM.Configured()))
}

func agentResponseFrom(state agents.AgentState, configured bool) agentResponse {
	return agentResponse{Revision: state.Revision, ActiveVersion: state.ActiveVersion, ID: state.ID, Name: state.Name,
		Instructions: state.Instructions, SafetyRules: state.SafetyRules, QualificationFields: state.QualificationFields, Configured: configured}
}
