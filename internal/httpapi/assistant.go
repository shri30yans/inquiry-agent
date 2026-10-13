package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (s *Server) getAssistantSettings(w http.ResponseWriter, r *http.Request, org string) {
	role, ok := principal(r).RoleIn(org)
	var enabled bool
	var instructions string
	err := s.q.QueryRow(r.Context(), `SELECT enabled,instructions FROM assistant_settings WHERE org_id=$1::uuid`, org).Scan(&enabled, &instructions)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.serverError(w, r, err)
		return
	}
	canManage := ok && role.IsAdmin()
	writeJSON(w, 200, assistantSettingsResponse{Enabled: enabled, Instructions: instructions, Mode: "draft_only", Configured: s.cfg.LLM.APIKey != "", CanManage: &canManage})
}

func (s *Server) saveAssistantSettings(w http.ResponseWriter, r *http.Request, org string) {
	p := principal(r)
	if err := s.id.Authorize(r.Context(), p, org, identity.ActionAssistantManage); err != nil {
		writeError(w, 403, "assistant settings require an administrator")
		return
	}
	var in struct {
		Enabled      bool   `json:"enabled"`
		Instructions string `json:"instructions"`
	}
	if !decodeRequest(w, r, &in, "invalid assistant settings") {
		return
	}
	if len(in.Instructions) > 4000 {
		writeError(w, 400, "instructions must be at most 4000 characters")
		return
	}
	if in.Enabled && s.cfg.LLM.APIKey == "" {
		writeError(w, 503, "configure OPENAI_API_KEY before enabling assistant drafts")
		return
	}
	in.Instructions = strings.TrimSpace(in.Instructions)
	_, err := s.q.Exec(r.Context(), `INSERT INTO assistant_settings(org_id,enabled,instructions,updated_by) VALUES($1::uuid,$2,$3,$4::uuid) ON CONFLICT(org_id) DO UPDATE SET enabled=excluded.enabled,instructions=excluded.instructions,updated_by=excluded.updated_by`, org, in.Enabled, in.Instructions, p.UserID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, assistantSettingsResponse{Enabled: in.Enabled, Instructions: in.Instructions, Mode: "draft_only", Configured: s.cfg.LLM.APIKey != ""})
}

func (s *Server) rejectAssistantDraft(w http.ResponseWriter, r *http.Request, org, draftID string) {
	if ids.Validate(draftID) != nil {
		writeError(w, http.StatusBadRequest, "invalid draft id")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeRequest(w, r, &in, "invalid draft rejection") {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len(in.Reason) > 1000 {
		writeError(w, http.StatusBadRequest, "provide a rejection reason of 1 to 1000 characters")
		return
	}
	result, err := s.q.Exec(r.Context(), `UPDATE drafts SET status='rejected',rejection_reason=$3,reviewed_by=$4::uuid,reviewed_at=now() WHERE id=$1::uuid AND org_id=$2::uuid AND status IN ('proposed','edited')`, draftID, org, in.Reason, principal(r).UserID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "draft is no longer awaiting review")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
