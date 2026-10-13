package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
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
	in.Reason = strings.TrimSpace(in.Reason)
	if ids.Validate(conversationID) != nil {
		writeError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}
	if len(in.Reason) == 0 || len(in.Reason) > 500 || in.SLAMinutes < 0 || in.SLAMinutes > 10080 {
		writeError(w, http.StatusBadRequest, "provide a reason of 1 to 500 characters and an SLA from 0 to 10080 minutes")
		return
	}
	if in.AssigneeUserID != nil && *in.AssigneeUserID != "" {
		if ids.Validate(*in.AssigneeUserID) != nil {
			writeError(w, http.StatusBadRequest, "invalid assignee id")
			return
		}
		var active bool
		if err := s.q.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, *in.AssigneeUserID).Scan(&active); err != nil {
			s.serverError(w, r, err)
			return
		}
		if !active {
			writeError(w, http.StatusUnprocessableEntity, "assignee must be an active member of this workspace")
			return
		}
	}
	var escalationID string
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		var previousID *string
		if err := tx.QueryRow(ctx, `SELECT assignee_user_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, conversationID, org).Scan(&previousID); err != nil {
			return err
		}
		var sourceMessageID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM messages WHERE conversation_id=$1::uuid AND org_id=$2::uuid AND direction='inbound' ORDER BY sent_at DESC,created_at DESC LIMIT 1`, conversationID, org).Scan(&sourceMessageID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNoInboundMessage
			}
			return err
		}
		var assigneeID *string
		if err := tx.QueryRow(ctx, `UPDATE conversations SET status='needs_attention',human_takeover=true,assignee_user_id=CASE WHEN $3 THEN NULLIF($4,'')::uuid ELSE assignee_user_id END,resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid RETURNING assignee_user_id::text`, conversationID, org, in.AssigneeUserID != nil, dereference(in.AssigneeUserID)).Scan(&assigneeID); err != nil {
			return err
		}
		previous, next := dereference(previousID), dereference(assigneeID)
		if previous != next {
			if _, err := tx.Exec(ctx, `INSERT INTO conversation_assignment_events(org_id,conversation_id,previous_user_id,assigned_user_id,actor_user_id,source) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5::uuid,'manual')`, org, conversationID, previous, next, principal(r).UserID); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `INSERT INTO conversation_escalations(org_id,conversation_id,source_message_id,reason,sla_due_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,CASE WHEN $5>0 THEN now()+($5*interval '1 minute') ELSE NULL END) RETURNING id::text`, org, conversationID, sourceMessageID, in.Reason, in.SLAMinutes).Scan(&escalationID)
	})
	if errors.Is(err, errNoInboundMessage) {
		writeError(w, http.StatusUnprocessableEntity, "conversation has no inbound message to escalate")
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, idStatusResponse{ID: escalationID, Status: "needs_attention"})
}

var errNoInboundMessage = errors.New("conversation has no inbound message")

func dereference(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
