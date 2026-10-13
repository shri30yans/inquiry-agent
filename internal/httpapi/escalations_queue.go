package httpapi

import (
	"net/http"
	"strings"
	"time"
)

type escalationQueueItem struct {
	ID             string     `json:"id"`
	ConversationID string     `json:"conversation_id"`
	Channel        string     `json:"channel"`
	Subject        string     `json:"subject"`
	Status         string     `json:"status"`
	ContactName    string     `json:"contact_name"`
	ContactAddress string     `json:"contact_address"`
	AssigneeUserID *string    `json:"assignee_user_id"`
	AssigneeName   string     `json:"assignee_name"`
	Reason         string     `json:"reason"`
	RuleName       string     `json:"rule_name"`
	CreatedAt      time.Time  `json:"created_at"`
	SLADueAt       *time.Time `json:"sla_due_at"`
}

func (s *Server) escalationQueue(w http.ResponseWriter, r *http.Request, org string) {
	view := strings.TrimSpace(r.URL.Query().Get("view"))
	if view == "" {
		view = "active"
	}
	if view != "active" && view != "history" {
		writeError(w, http.StatusBadRequest, "view must be active or history")
		return
	}
	rows, err := s.q.Query(r.Context(), `
		SELECT e.id::text,c.id::text,c.channel,c.subject,c.status,
		       COALESCE(contact.from_name,''),COALESCE(contact.from_addr::text,contact.to_addrs[1]::text,''),
		       c.assignee_user_id::text,COALESCE(NULLIF(u.display_name,''),u.email::text,''),
		       e.reason,COALESCE(rule.name,''),e.created_at,e.sla_due_at
		FROM conversation_escalations e
		JOIN conversations c ON c.id=e.conversation_id AND c.org_id=e.org_id
		LEFT JOIN users u ON u.id=c.assignee_user_id
		LEFT JOIN escalation_rules rule ON rule.id=e.rule_id
		LEFT JOIN LATERAL (
		  SELECT from_name,from_addr,to_addrs FROM messages
		  WHERE org_id=e.org_id AND conversation_id=e.conversation_id AND direction='inbound'
		  ORDER BY sent_at,created_at LIMIT 1
		) contact ON true
		WHERE e.org_id=$1::uuid AND (($2='active' AND c.status='needs_attention') OR $2='history')
		  AND ($2='history' OR NOT EXISTS (
		    SELECT 1 FROM conversation_escalations newer
		    WHERE newer.org_id=e.org_id AND newer.conversation_id=e.conversation_id
		      AND (newer.created_at,newer.id)>(e.created_at,e.id)
		  ))
		ORDER BY CASE WHEN e.sla_due_at IS NOT NULL AND e.sla_due_at<=now() AND c.status='needs_attention' THEN 0
		              WHEN e.sla_due_at IS NOT NULL AND c.status='needs_attention' THEN 1 ELSE 2 END,
		         e.sla_due_at ASC NULLS LAST,e.created_at DESC
		LIMIT 500`, org, view)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer rows.Close()
	out := make([]escalationQueueItem, 0)
	for rows.Next() {
		var item escalationQueueItem
		if err := rows.Scan(&item.ID, &item.ConversationID, &item.Channel, &item.Subject, &item.Status,
			&item.ContactName, &item.ContactAddress, &item.AssigneeUserID, &item.AssigneeName,
			&item.Reason, &item.RuleName, &item.CreatedAt, &item.SLADueAt); err != nil {
			s.serverError(w, r, err)
			return
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
