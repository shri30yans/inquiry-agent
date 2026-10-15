package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (s *Server) conversations(w http.ResponseWriter, r *http.Request, org string) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	channel := strings.TrimSpace(r.URL.Query().Get("channel"))
	assignee := strings.TrimSpace(r.URL.Query().Get("assignee"))
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if status != "" && status != "all" && status != "archived" && status != "open" && status != "waiting_customer" && status != "pending_approval" && status != "needs_attention" && status != "resolved" {
		writeError(w, 400, "unsupported conversation status")
		return
	}
	if channel != "" && channel != "email" && channel != "whatsapp" && channel != "website" {
		writeError(w, 400, "unsupported conversation channel")
		return
	}
	if assignee != "" && assignee != "unassigned" && ids.Validate(assignee) != nil {
		writeError(w, 400, "invalid assignee filter")
		return
	}
	if utf8.RuneCountInString(tag) > 40 || utf8.RuneCountInString(search) > 160 {
		writeError(w, 400, "tag or search text is too long")
		return
	}
	unreadOnly := false
	if raw := r.URL.Query().Get("unread"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, 400, "unread must be true or false")
			return
		}
		unreadOnly = value
	}
	archived := status == "archived"
	statusFilter := status
	if status == "all" || status == "archived" {
		statusFilter = ""
	}
	rows, e := s.q.Query(r.Context(), `SELECT c.id::text,c.channel,c.subject,c.status,c.unread_count,c.last_message_at,COALESCE(m.body_text,''),COALESCE(contact.from_name,''),COALESCE(contact.from_addr::text,contact.to_addrs[1]::text,''),c.assignee_user_id::text,COALESCE(NULLIF(assignee.display_name,''),assignee.email::text,'') FROM conversations c LEFT JOIN users assignee ON assignee.id=c.assignee_user_id LEFT JOIN customers customer ON customer.id=c.customer_id AND customer.org_id=c.org_id LEFT JOIN LATERAL (SELECT body_text FROM messages WHERE org_id=c.org_id AND conversation_id=c.id ORDER BY sent_at DESC LIMIT 1) m ON true LEFT JOIN LATERAL (SELECT from_name,from_addr,to_addrs FROM messages WHERE org_id=c.org_id AND conversation_id=c.id AND direction='inbound' ORDER BY sent_at LIMIT 1) contact ON true WHERE c.org_id=$1::uuid AND (c.status='archived')=$2 AND ($3='' OR c.status=$3) AND ($4='' OR c.channel=$4) AND ($5='' OR ($5='unassigned' AND c.assignee_user_id IS NULL) OR c.assignee_user_id=CASE WHEN $5 IN ('','unassigned') THEN NULL ELSE $5::uuid END) AND (NOT $6 OR c.unread_count>0) AND ($7='' OR EXISTS(SELECT 1 FROM unnest(customer.tags) AS tag(value) WHERE value ILIKE $7)) AND ($8='' OR c.subject ILIKE '%'||$8||'%' OR contact.from_name ILIKE '%'||$8||'%' OR contact.from_addr::text ILIKE '%'||$8||'%' OR EXISTS(SELECT 1 FROM messages sm WHERE sm.org_id=c.org_id AND sm.conversation_id=c.id AND sm.body_text ILIKE '%'||$8||'%') OR EXISTS(SELECT 1 FROM customer_identities ci WHERE ci.org_id=c.org_id AND ci.customer_id=c.customer_id AND ci.value ILIKE '%'||$8||'%')) ORDER BY c.last_message_at DESC NULLS LAST LIMIT 200`, org, archived, statusFilter, channel, assignee, unreadOnly, tag, search)
	if e != nil {
		s.serverError(w, r, e)
		return
	}
	defer rows.Close()
	out := []conversationSummary{}
	for rows.Next() {
		var id, ch, sub, st, body, name, addr, assigneeName string
		var assigneeID *string
		var unread int
		var at *time.Time
		if e = rows.Scan(&id, &ch, &sub, &st, &unread, &at, &body, &name, &addr, &assigneeID, &assigneeName); e != nil {
			s.serverError(w, r, e)
			return
		}
		out = append(out, conversationSummary{
			ID: id, Channel: ch, Subject: sub, Status: st, UnreadCount: unread,
			LastMessageAt: at, Preview: body, ContactName: name, ContactAddress: addr,
			AssigneeUserID: assigneeID, AssigneeName: assigneeName,
		})
	}
	if err := rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *Server) conversation(w http.ResponseWriter, r *http.Request, org, id string) {
	if _, err := s.q.Exec(r.Context(), `UPDATE conversations SET unread_count=0 WHERE id=$1::uuid AND org_id=$2::uuid`, id, org); err != nil {
		s.serverError(w, r, err)
		return
	}
	c := conversationDetail{}
	var contactID *string
	var contactName, contactCompany string
	e := s.q.QueryRow(r.Context(), `SELECT c.id::text,c.account_id::text,c.channel,c.subject,c.status,c.unread_count,c.human_takeover,c.assignee_user_id::text,COALESCE(NULLIF(u.display_name,''),u.email::text,''),COALESCE(e.reason,''),e.sla_due_at,cu.id::text,COALESCE(cu.display_name,''),COALESCE(cu.company,'') FROM conversations c LEFT JOIN users u ON u.id=c.assignee_user_id LEFT JOIN customers cu ON cu.id=c.customer_id AND cu.org_id=c.org_id LEFT JOIN LATERAL (SELECT reason,sla_due_at FROM conversation_escalations WHERE conversation_id=c.id AND org_id=c.org_id ORDER BY created_at DESC LIMIT 1) e ON true WHERE c.id=$1::uuid AND c.org_id=$2::uuid`, id, org).Scan(&c.ID, &c.AccountID, &c.Channel, &c.Subject, &c.Status, &c.UnreadCount, &c.HumanTakeover, &c.AssigneeUserID, &c.AssigneeName, &c.EscalationReason, &c.EscalationDueAt, &contactID, &contactName, &contactCompany)
	if e != nil {
		s.serverError(w, r, e)
		return
	}
	if contactID != nil {
		c.Contact = &conversationContact{ID: *contactID, DisplayName: contactName, Company: contactCompany}
	}
	rows, e := s.q.Query(r.Context(), `SELECT id::text,direction,channel,from_name,COALESCE(from_addr::text,''),to_addrs::text[],subject,body_text,body_html,template_name,delivery_status,reconcile_required,sent_at,ai_generated FROM messages WHERE conversation_id=$1::uuid AND org_id=$2::uuid ORDER BY sent_at,created_at,id`, id, org)
	if e != nil {
		s.serverError(w, r, e)
		return
	}
	defer rows.Close()
	msgs := []conversationMessage{}
	var latestInboundAt *time.Time
	for rows.Next() {
		var mid, d, ch, name, from, sub, body string
		var to []string
		var html *string
		var templateName *string
		var status *string
		var reconcileRequired bool
		var at time.Time
		var ai bool
		if e = rows.Scan(&mid, &d, &ch, &name, &from, &to, &sub, &body, &html, &templateName, &status, &reconcileRequired, &at, &ai); e != nil {
			s.serverError(w, r, e)
			return
		}
		if d == "inbound" {
			inboundAt := at
			latestInboundAt = &inboundAt
		}
		msgs = append(msgs, conversationMessage{
			ID: mid, Direction: d, Channel: ch, FromName: name, From: from, To: to,
			Subject: sub, BodyText: body, BodyHTML: html, TemplateName: templateName, DeliveryStatus: status, ReconcileRequired: reconcileRequired,
			SentAt: at, AIGenerated: ai,
		})
	}
	if err := rows.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}
	rows.Close()
	attachmentRows, err := s.q.Query(r.Context(), `SELECT id::text,message_id::text,filename,content_type,size_bytes,inline_display,status FROM message_attachments WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND message_id IS NOT NULL ORDER BY created_at,id`, org, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	attachmentsByMessage := make(map[string][]conversationAttachment)
	for attachmentRows.Next() {
		var attachment conversationAttachment
		var messageID string
		if err = attachmentRows.Scan(&attachment.ID, &messageID, &attachment.Filename, &attachment.ContentType, &attachment.SizeBytes, &attachment.Inline, &attachment.Status); err != nil {
			attachmentRows.Close()
			s.serverError(w, r, err)
			return
		}
		attachmentsByMessage[messageID] = append(attachmentsByMessage[messageID], attachment)
	}
	if err = attachmentRows.Err(); err != nil {
		attachmentRows.Close()
		s.serverError(w, r, err)
		return
	}
	attachmentRows.Close()
	for i := range msgs {
		msgs[i].Attachments = attachmentsByMessage[msgs[i].ID]
	}
	c.Messages = msgs
	c.WhatsAppServiceWindowOpen = c.Channel == "whatsapp" && whatsAppServiceWindowOpen(latestInboundAt, time.Now().UTC())
	drafts, err := s.q.Query(r.Context(), `SELECT id::text,body_text,category,confidence,rationale,unanswered_questions,knowledge_context,created_at FROM drafts WHERE conversation_id=$1::uuid AND org_id=$2::uuid AND status IN ('proposed','edited') ORDER BY created_at DESC LIMIT 3`, id, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	suggestions := []assistantDraft{}
	for drafts.Next() {
		var did, body, rationale string
		var category *string
		var confidence *float64
		var unanswered []string
		var knowledgeContext json.RawMessage
		var created time.Time
		if err = drafts.Scan(&did, &body, &category, &confidence, &rationale, &unanswered, &knowledgeContext, &created); err != nil {
			drafts.Close()
			s.serverError(w, r, err)
			return
		}
		suggestions = append(suggestions, assistantDraft{
			ID: did, BodyText: body, Category: category, Confidence: confidence,
			Rationale: rationale, UnansweredQuestions: unanswered, KnowledgeContext: knowledgeContext, CreatedAt: created,
		})
	}
	if err = drafts.Err(); err != nil {
		drafts.Close()
		s.serverError(w, r, err)
		return
	}
	drafts.Close()
	c.Drafts = suggestions
	writeJSON(w, 200, c)
}

func (s *Server) updateConversation(w http.ResponseWriter, r *http.Request, org, id string) {
	var in struct {
		Status         *string `json:"status"`
		AssigneeUserID *string `json:"assignee_user_id"`
		HumanTakeover  *bool   `json:"human_takeover"`
	}
	if !decodeRequest(w, r, &in, "invalid conversation update") {
		return
	}
	if in.Status == nil && in.AssigneeUserID == nil && in.HumanTakeover == nil {
		writeError(w, http.StatusBadRequest, "provide a status, assignee, or AI handling update")
		return
	}
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}
	if in.Status != nil {
		switch *in.Status {
		case "open", "waiting_customer", "needs_attention", "resolved", "archived":
		default:
			writeError(w, http.StatusBadRequest, "unsupported conversation status")
			return
		}
	}
	newAssignee := ""
	if in.AssigneeUserID != nil {
		newAssignee = *in.AssigneeUserID
		if newAssignee != "" {
			if ids.Validate(newAssignee) != nil {
				writeError(w, http.StatusBadRequest, "invalid assignee id")
				return
			}
			var active bool
			err := s.q.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, newAssignee).Scan(&active)
			if err != nil {
				s.serverError(w, r, err)
				return
			}
			if !active {
				writeError(w, http.StatusUnprocessableEntity, "assignee must be an active member of this workspace")
				return
			}
		}
	}
	var status string
	var assignedID *string
	err := s.tx.Tx(r.Context(), func(ctx context.Context, tx db.Querier) error {
		var previousID *string
		if err := tx.QueryRow(ctx, `SELECT assignee_user_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, id, org).Scan(&previousID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE conversations SET status=COALESCE($3,status),assignee_user_id=CASE WHEN $4 THEN NULLIF($5,'')::uuid ELSE assignee_user_id END,human_takeover=CASE WHEN $6 THEN $7 WHEN COALESCE($3,status)='needs_attention' THEN true WHEN $4 THEN NULLIF($5,'') IS NOT NULL ELSE human_takeover END,resolved_at=CASE WHEN COALESCE($3,status)='resolved' THEN COALESCE(resolved_at,now()) ELSE NULL END WHERE id=$1::uuid AND org_id=$2::uuid RETURNING status,assignee_user_id::text`, id, org, in.Status, in.AssigneeUserID != nil, newAssignee, in.HumanTakeover != nil, in.HumanTakeover).Scan(&status, &assignedID); err != nil {
			return err
		}
		previousValue, assignedValue := "", ""
		if previousID != nil {
			previousValue = *previousID
		}
		if assignedID != nil {
			assignedValue = *assignedID
		}
		if previousValue != assignedValue {
			_, err := tx.Exec(ctx, `INSERT INTO conversation_assignment_events(org_id,conversation_id,previous_user_id,assigned_user_id,actor_user_id,source) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5::uuid,'manual')`, org, id, previousValue, assignedValue, principal(r).UserID)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "conversation not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, conversationAssignmentResponse{Status: status, AssigneeUserID: assignedID})
}
