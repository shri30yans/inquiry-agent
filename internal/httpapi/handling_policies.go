package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type handlingPolicyResponse struct {
	Revision          int64                   `json:"revision"`
	EscalationRuleIDs []string                `json:"escalation_rule_ids"`
	KnownAnswers      []handling.PolicyAnswer `json:"known_answers"`
	IsSystemDefault   bool                    `json:"is_system_default"`
	ID                string                  `json:"id"`
	Name              string                  `json:"name"`
	ResponseMode      string                  `json:"response_mode"`
	HandoffMessage    string                  `json:"handoff_message"`
	AgentID           *string                 `json:"agent_id"`
	AgentName         *string                 `json:"agent_name"`
	Configured        bool                    `json:"configured"`
}

type handlingPolicyInput struct {
	ExpectedRevision  int64                   `json:"expected_revision"`
	EscalationRuleIDs []string                `json:"escalation_rule_ids"`
	KnownAnswers      []handling.PolicyAnswer `json:"known_answers"`
	Name              string                  `json:"name"`
	ResponseMode      string                  `json:"response_mode"`
	HandoffMessage    string                  `json:"handoff_message"`
	AgentID           *string                 `json:"agent_id"`
}

func (s *Server) handlingPolicies(w http.ResponseWriter, r *http.Request, org string) {
	items, err := s.handlingRepo.List(r.Context(), org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	role, ok := principal(r).RoleIn(org)
	configured := s.cfg.LLM.Configured()
	out := make([]handlingPolicyResponse, len(items))
	for i, p := range items {
		out[i] = policyResponse(p, configured)
	}
	writeJSON(w, http.StatusOK, struct {
		Policies   []handlingPolicyResponse `json:"policies"`
		Configured bool                     `json:"configured"`
		CanManage  bool                     `json:"can_manage"`
	}{out, configured, ok && role.IsAdmin()})
}

func (s *Server) createHandlingPolicy(w http.ResponseWriter, r *http.Request, org string) {
	var in handlingPolicyInput
	if !decodeRequest(w, r, &in, "invalid handling policy") {
		return
	}
	domain := handling.CleanPolicyInput(handling.PolicyInput(in))
	if err := handling.ValidatePolicy(domain, s.cfg.LLM.Configured()); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	p, err := s.handlingRepo.Create(r.Context(), org, principal(r).UserID, domain)
	if err != nil {
		s.writePolicyError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, policyResponse(p, s.cfg.LLM.Configured()))
}

func (s *Server) updateHandlingPolicy(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid handling policy id")
		return
	}
	var in handlingPolicyInput
	if !decodeRequest(w, r, &in, "invalid handling policy") {
		return
	}
	if in.ExpectedRevision < 1 {
		writeError(w, http.StatusBadRequest, "reload the policy before saving; expected_revision is required")
		return
	}
	domain := handling.CleanPolicyInput(handling.PolicyInput(in))
	if err := handling.ValidatePolicy(domain, s.cfg.LLM.Configured()); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	p, err := s.handlingRepo.Update(r.Context(), org, id, principal(r).UserID, domain)
	if err != nil {
		s.writePolicyError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, policyResponse(p, s.cfg.LLM.Configured()))
}

func (s *Server) assignChannelHandlingPolicy(w http.ResponseWriter, r *http.Request, org, channelID string) {
	if ids.Validate(channelID) != nil {
		writeError(w, http.StatusBadRequest, "invalid channel id")
		return
	}
	var in struct {
		PolicyID string `json:"policy_id"`
	}
	if !decodeRequest(w, r, &in, "invalid handling policy assignment") {
		return
	}
	if ids.Validate(in.PolicyID) != nil {
		writeError(w, http.StatusBadRequest, "invalid handling policy id")
		return
	}
	err := s.handlingRepo.AssignDefault(r.Context(), org, channelID, in.PolicyID, principal(r).UserID)
	switch {
	case errors.Is(err, handling.ErrChannelNotFound):
		writeError(w, http.StatusNotFound, "channel not found")
	case errors.Is(err, handling.ErrPolicyNotFound):
		writeError(w, http.StatusNotFound, "handling policy not found in this workspace")
	case err != nil:
		s.serverError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) writePolicyError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, handling.ErrPolicyEscalationNotFound):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, handling.ErrAgentNotFound):
		writeError(w, http.StatusBadRequest, "the selected Agent does not belong to this workspace")
	case errors.Is(err, handling.ErrAgentUnpublished):
		writeError(w, http.StatusBadRequest, "The selected Agent has no published version. Publish it before using it in a response policy.")
	case errors.Is(err, handling.ErrRevisionConflict):
		writeError(w, http.StatusConflict, "This policy changed while you were editing. Reload it before saving your changes.")
	case errors.Is(err, handling.ErrPolicyNotFound):
		writeError(w, http.StatusNotFound, "handling policy not found")
	case handling.IsCheckViolation(err):
		writeError(w, http.StatusBadRequest, "the default human inbox policy must remain human-only")
	case handling.UniqueViolation(err):
		writeError(w, http.StatusConflict, handling.PolicyConflictMessage(err))
	default:
		s.serverError(w, r, err)
	}
}

func policyResponse(p handling.Policy, configured bool) handlingPolicyResponse {
	if p.EscalationRuleIDs == nil {
		p.EscalationRuleIDs = []string{}
	}
	if p.KnownAnswers == nil {
		p.KnownAnswers = []handling.PolicyAnswer{}
	}
	return handlingPolicyResponse{Revision: p.Revision, EscalationRuleIDs: p.EscalationRuleIDs, KnownAnswers: p.KnownAnswers, IsSystemDefault: p.IsSystemDefault, ID: p.ID, Name: p.Name, ResponseMode: p.ResponseMode, HandoffMessage: p.HandoffMessage, AgentID: p.AgentID, AgentName: p.AgentName, Configured: configured}
}
