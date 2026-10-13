package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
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
	rows, err := s.q.Query(r.Context(), `SELECT r.id::text,r.name,r.match_text,r.assigned_user_id::text,COALESCE(u.display_name,''),r.priority,r.sla_minutes,r.enabled FROM escalation_rules r LEFT JOIN users u ON u.id=r.assigned_user_id WHERE r.org_id=$1::uuid ORDER BY r.priority DESC,r.created_at,r.id`, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	out := make([]savedEscalationRule, 0)
	for rows.Next() {
		var rule savedEscalationRule
		if err = rows.Scan(&rule.ID, &rule.Name, &rule.MatchText, &rule.AssigneeUserID, &rule.AssigneeName, &rule.Priority, &rule.SLAMinutes, &rule.Enabled); err != nil {
			s.serverError(w, r, err)
			return
		}
		out = append(out, rule)
	}
	if err = rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createEscalationRule(w http.ResponseWriter, r *http.Request, org string) {
	var in struct {
		Name           string `json:"name"`
		MatchText      string `json:"match_text"`
		AssigneeUserID string `json:"assignee_user_id"`
		Priority       int    `json:"priority"`
		SLAMinutes     int    `json:"sla_minutes"`
	}
	if !decodeRequest(w, r, &in, "invalid escalation rule") {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.MatchText = strings.TrimSpace(in.MatchText)
	in.AssigneeUserID = strings.TrimSpace(in.AssigneeUserID)
	if len(in.Name) == 0 || len(in.Name) > 120 || len(in.MatchText) == 0 || len(in.MatchText) > 200 || in.Priority < 0 || in.Priority > 1000 || in.SLAMinutes < 0 || in.SLAMinutes > 10080 {
		writeError(w, http.StatusBadRequest, "provide a rule name, a phrase to match, priority from 0 to 1000, and an SLA from 0 to 10080 minutes")
		return
	}
	if in.AssigneeUserID != "" {
		if ids.Validate(in.AssigneeUserID) != nil {
			writeError(w, http.StatusBadRequest, "invalid assignee id")
			return
		}
		var active bool
		if err := s.q.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, in.AssigneeUserID).Scan(&active); err != nil {
			s.serverError(w, r, err)
			return
		}
		if !active {
			writeError(w, http.StatusUnprocessableEntity, "rule assignee must be an active workspace member")
			return
		}
	}
	var id string
	err := s.q.QueryRow(r.Context(), `INSERT INTO escalation_rules(org_id,name,match_text,assigned_user_id,priority,sla_minutes) VALUES($1::uuid,$2,$3,NULLIF($4,'')::uuid,$5,$6) RETURNING id::text`, org, in.Name, in.MatchText, in.AssigneeUserID, in.Priority, in.SLAMinutes).Scan(&id)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			writeError(w, http.StatusConflict, "an escalation rule already uses that name")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, idResponse{ID: id})
}

func (s *Server) deleteEscalationRule(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid escalation rule id")
		return
	}
	result, err := s.q.Exec(r.Context(), `DELETE FROM escalation_rules WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "escalation rule not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
