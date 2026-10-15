package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/workflowbuilder"
)

func (s *Server) generateWorkflow(w http.ResponseWriter, r *http.Request, org string) {
	if !s.limitAction(w, r, "workflow.generate", 5, time.Minute) {
		return
	}
	if s.workflowBuilder == nil {
		writeError(w, http.StatusServiceUnavailable, "configure OPENAI_API_KEY to generate workflow drafts")
		return
	}
	var input struct {
		Goal     string   `json:"goal"`
		Channels []string `json:"channels"`
	}
	if !decodeRequest(w, r, &input, "invalid workflow request") {
		return
	}
	input.Goal = strings.TrimSpace(input.Goal)
	if input.Goal == "" || len([]rune(input.Goal)) > 2000 || len(input.Channels) == 0 || len(input.Channels) > 2 {
		writeError(w, http.StatusBadRequest, "describe the goal in 1 to 2000 characters and choose one or more channels")
		return
	}
	channelRows, err := s.q.Query(r.Context(), `SELECT DISTINCT channel FROM channel_accounts WHERE org_id=$1::uuid AND status='active'`, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	connected := map[string]bool{}
	for channelRows.Next() {
		var channel string
		if err := channelRows.Scan(&channel); err != nil {
			channelRows.Close()
			s.serverError(w, r, err)
			return
		}
		connected[channel] = true
	}
	if err := channelRows.Err(); err != nil {
		channelRows.Close()
		s.serverError(w, r, err)
		return
	}
	channelRows.Close()
	for _, channel := range input.Channels {
		if !connected[channel] {
			writeError(w, http.StatusBadRequest, "select only channels that are connected and verified")
			return
		}
	}
	rows, err := s.q.Query(r.Context(), `SELECT u.id::text,COALESCE(NULLIF(u.display_name,''),'Workspace member '||row_number() OVER (ORDER BY u.id)::text) FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.status='active' AND u.status='active' ORDER BY lower(COALESCE(NULLIF(u.display_name,''),u.email::text)),u.id LIMIT 101`, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	members := make([]workflowbuilder.Member, 0)
	for rows.Next() {
		var member workflowbuilder.Member
		if err := rows.Scan(&member.ID, &member.Name); err != nil {
			rows.Close()
			s.serverError(w, r, err)
			return
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		s.serverError(w, r, err)
		return
	}
	rows.Close()
	if len(members) > 100 {
		writeError(w, http.StatusConflict, "this workspace has too many active members for automatic workflow assignment; configure actions manually")
		return
	}
	generated, err := s.workflowBuilder.Generate(r.Context(), workflowbuilder.Request{Goal: input.Goal, Channels: input.Channels, Members: members})
	if err != nil {
		status := http.StatusBadGateway
		if strings.Contains(err.Error(), "describe the workflow") || strings.Contains(err.Error(), "select one or more connected channels") || strings.Contains(err.Error(), "unsupported workflow channel") {
			status = http.StatusBadRequest
		}
		writeError(w, status, secrets.Redact(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, generated)
}
