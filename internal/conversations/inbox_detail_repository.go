package conversations

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r *PostgresInboxRepository) MarkRead(ctx context.Context, org, id, user string) error {
	_, err := r.q.Exec(ctx, `INSERT INTO conversation_read_states(org_id,conversation_id,user_id,last_read_at) SELECT org_id,id,$3::uuid,now() FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid ON CONFLICT(org_id,conversation_id,user_id) DO UPDATE SET last_read_at=EXCLUDED.last_read_at`, id, org, user)
	if err != nil {
		return fmt.Errorf("conversations: mark read: %w", err)
	}
	return nil
}

func (r *PostgresInboxRepository) Detail(ctx context.Context, org, id string) (Detail, error) {
	var result Detail
	var contactID *string
	var contactName, contactCompany string
	err := r.q.QueryRow(ctx, `SELECT c.id::text,c.account_id::text,c.channel,c.subject,c.status,c.priority,c.human_takeover,c.assignee_user_id::text,COALESCE(NULLIF(u.display_name,''),u.email::text,''),COALESCE(e.reason,''),e.sla_due_at,cu.id::text,COALESCE(cu.display_name,''),COALESCE(cu.company,''),EXISTS(SELECT 1 FROM conversation_activity_events ev WHERE ev.org_id=c.org_id AND ev.conversation_id=c.id AND ev.kind='reopened' AND ev.created_at>COALESCE((SELECT max(done.created_at) FROM conversation_activity_events done WHERE done.org_id=c.org_id AND done.conversation_id=c.id AND done.kind IN ('teammate_replied','resolved')),'-infinity'::timestamptz)) FROM conversations c LEFT JOIN users u ON u.id=c.assignee_user_id LEFT JOIN customers cu ON cu.id=c.customer_id AND cu.org_id=c.org_id LEFT JOIN LATERAL (SELECT reason,sla_due_at FROM conversation_escalations WHERE conversation_id=c.id AND org_id=c.org_id ORDER BY created_at DESC LIMIT 1) e ON true WHERE c.id=$1::uuid AND c.org_id=$2::uuid`, id, org).Scan(&result.ID, &result.AccountID, &result.Channel, &result.Subject, &result.Status, &result.Priority, &result.HumanTakeover, &result.AssigneeUserID, &result.AssigneeName, &result.EscalationReason, &result.EscalationDueAt, &contactID, &contactName, &contactCompany, &result.Reopened)
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, ErrInboxNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("conversations: load detail: %w", err)
	}
	if contactID != nil {
		result.Contact = &ContactSummary{ID: *contactID, DisplayName: contactName, Company: contactCompany}
	}
	result.Messages = make([]Message, 0)
	rows, err := r.q.Query(ctx, `SELECT id::text,direction,channel,from_name,COALESCE(from_addr::text,''),to_addrs::text[],subject,body_text,body_html,template_name,delivery_status,reconcile_required,sent_at,ai_generated FROM messages WHERE conversation_id=$1::uuid AND org_id=$2::uuid ORDER BY sent_at,created_at,id`, id, org)
	if err != nil {
		return Detail{}, fmt.Errorf("conversations: load messages: %w", err)
	}
	var latestInbound *time.Time
	for rows.Next() {
		var item Message
		if err := rows.Scan(&item.ID, &item.Direction, &item.Channel, &item.FromName, &item.From, &item.To, &item.Subject, &item.BodyText, &item.BodyHTML, &item.TemplateName, &item.DeliveryStatus, &item.ReconcileRequired, &item.SentAt, &item.AIGenerated); err != nil {
			rows.Close()
			return Detail{}, fmt.Errorf("conversations: scan message: %w", err)
		}
		if item.Direction == "inbound" {
			receivedAt := item.SentAt
			latestInbound = &receivedAt
		}
		result.Messages = append(result.Messages, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Detail{}, fmt.Errorf("conversations: read messages: %w", err)
	}
	rows.Close()
	if err := r.attachments(ctx, org, id, result.Messages); err != nil {
		return Detail{}, err
	}
	result.WhatsAppServiceWindowOpen = result.Channel == "whatsapp" && ServiceWindowOpen(latestInbound, time.Now().UTC())
	if err := r.drafts(ctx, org, id, &result); err != nil {
		return Detail{}, err
	}
	if err := r.activity(ctx, org, id, &result); err != nil {
		return Detail{}, err
	}
	return result, nil
}

func (r *PostgresInboxRepository) attachments(ctx context.Context, org, id string, messages []Message) error {
	rows, err := r.q.Query(ctx, `SELECT id::text,message_id::text,filename,content_type,size_bytes,inline_display,status FROM message_attachments WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND message_id IS NOT NULL ORDER BY created_at,id`, org, id)
	if err != nil {
		return fmt.Errorf("conversations: load attachments: %w", err)
	}
	byMessage := make(map[string][]MessageAttachment)
	for rows.Next() {
		var messageID string
		var item MessageAttachment
		if err := rows.Scan(&item.ID, &messageID, &item.Filename, &item.ContentType, &item.SizeBytes, &item.Inline, &item.Status); err != nil {
			rows.Close()
			return fmt.Errorf("conversations: scan attachment: %w", err)
		}
		byMessage[messageID] = append(byMessage[messageID], item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("conversations: read attachments: %w", err)
	}
	rows.Close()
	for index := range messages {
		messages[index].Attachments = byMessage[messages[index].ID]
	}
	return nil
}

func (r *PostgresInboxRepository) drafts(ctx context.Context, org, id string, detail *Detail) error {
	rows, err := r.q.Query(ctx, `SELECT id::text,body_text,category,confidence,rationale,unanswered_questions,knowledge_context,created_at,source FROM drafts WHERE conversation_id=$1::uuid AND org_id=$2::uuid AND status IN ('proposed','edited') ORDER BY created_at DESC LIMIT 3`, id, org)
	if err != nil {
		return fmt.Errorf("conversations: load drafts: %w", err)
	}
	detail.Drafts = make([]Draft, 0)
	for rows.Next() {
		var item Draft
		if err := rows.Scan(&item.ID, &item.BodyText, &item.Category, &item.Confidence, &item.Rationale, &item.UnansweredQuestions, &item.KnowledgeContext, &item.CreatedAt, &item.Source); err != nil {
			rows.Close()
			return fmt.Errorf("conversations: scan draft: %w", err)
		}
		detail.Drafts = append(detail.Drafts, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("conversations: read drafts: %w", err)
	}
	rows.Close()
	return nil
}

func (r *PostgresInboxRepository) activity(ctx context.Context, org, id string, detail *Detail) error {
	rows, err := r.q.Query(ctx, `SELECT ev.kind,COALESCE(NULLIF(u.display_name,''),'Teammate'),ev.details,ev.created_at FROM conversation_activity_events ev LEFT JOIN users u ON u.id=ev.actor_user_id WHERE ev.org_id=$1::uuid AND ev.conversation_id=$2::uuid ORDER BY ev.created_at DESC,ev.id DESC LIMIT 50`, org, id)
	if err != nil {
		return fmt.Errorf("conversations: load activity: %w", err)
	}
	detail.Activity = make([]Activity, 0)
	for rows.Next() {
		var item Activity
		if err := rows.Scan(&item.Kind, &item.ActorName, &item.Details, &item.CreatedAt); err != nil {
			rows.Close()
			return fmt.Errorf("conversations: scan activity: %w", err)
		}
		detail.Activity = append(detail.Activity, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("conversations: read activity: %w", err)
	}
	rows.Close()
	if detail.Activity == nil {
		detail.Activity = []Activity{}
	}
	return nil
}
