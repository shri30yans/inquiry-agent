package workflows

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type runtimeRepository struct{}

type workflowRunWrite struct {
	Event                    liveEvent
	Status                   string
	Definition, Input, Trace []byte
	Detail                   string
}
type assignmentWrite struct{ OrganizationID, ConversationID, UserID, PreviousUserID string }
type escalationWrite struct {
	OrganizationID, ConversationID, SourceMessageID, Reason string
	SLAMinutes                                              int
	RunID                                                   string
}
type leadWrite struct{ OrganizationID, Title, ContactName, ContactEmail, OwnerID, ConversationID, RunID string }

func (runtimeRepository) pendingEvents(ctx context.Context, q db.Querier, limit int) ([]liveEvent, error) {
	rows, err := q.Query(ctx, `SELECT w.org_id::text,w.id::text,v.id::text,m.id::text,c.id::text,v.definition::text,m.channel,m.subject,m.body_text,COALESCE(m.from_name,''),COALESCE(m.from_addr::text,'') FROM workflows w JOIN organizations tenant ON tenant.id=w.org_id AND tenant.status='active' JOIN workflow_versions v ON v.id=w.current_version_id AND v.org_id=w.org_id AND v.status='published' JOIN messages m ON m.org_id=w.org_id AND m.direction='inbound' AND public.is_live_inbound(m.id,m.org_id) AND m.received_at>=GREATEST(v.published_at,COALESCE(w.active_since,v.published_at)) JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id WHERE w.status='active' AND NOT EXISTS(SELECT 1 FROM workflow_runs wr WHERE wr.org_id=w.org_id AND wr.workflow_id=w.id AND wr.source_message_id=m.id AND wr.mode='live') ORDER BY m.received_at,w.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]liveEvent, 0, limit)
	for rows.Next() {
		var event liveEvent
		if err := rows.Scan(&event.OrgID, &event.WorkflowID, &event.VersionID, &event.SourceMessageID, &event.ConversationID, &event.DefinitionJSON, &event.Channel, &event.Subject, &event.Body, &event.FromName, &event.FromAddress); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

func (runtimeRepository) createRun(ctx context.Context, tx db.Querier, event liveEvent, input []byte) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO workflow_runs(org_id,workflow_id,workflow_version_id,source_message_id,conversation_id,mode,status,definition_snapshot,input_snapshot,trace) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,'live','completed',$6::jsonb,$7::jsonb,'{}'::jsonb) RETURNING id::text`, event.OrgID, event.WorkflowID, event.VersionID, event.SourceMessageID, event.ConversationID, string(event.DefinitionJSON), string(input)).Scan(&id)
	return id, err
}

func (runtimeRepository) updateTrace(ctx context.Context, tx db.Querier, id string, trace []byte) error {
	_, err := tx.Exec(ctx, `UPDATE workflow_runs SET trace=$2::jsonb WHERE id=$1::uuid`, id, string(trace))
	return err
}

func (runtimeRepository) insertRun(ctx context.Context, q db.Querier, in workflowRunWrite) error {
	_, err := q.Exec(ctx, `INSERT INTO workflow_runs(org_id,workflow_id,workflow_version_id,source_message_id,conversation_id,mode,status,definition_snapshot,input_snapshot,trace,error_detail) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,'live',$6,$7::jsonb,$8::jsonb,$9::jsonb,NULLIF($10,'')) ON CONFLICT(org_id,workflow_id,source_message_id) WHERE source_message_id IS NOT NULL AND mode='live' DO NOTHING`, in.Event.OrgID, in.Event.WorkflowID, in.Event.VersionID, in.Event.SourceMessageID, in.Event.ConversationID, in.Status, string(in.Definition), string(in.Input), string(in.Trace), in.Detail)
	return err
}

func (runtimeRepository) activeMember(ctx context.Context, tx db.Querier, org, user string) (bool, error) {
	var active bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, user).Scan(&active)
	return active, err
}

func (runtimeRepository) lockAssignee(ctx context.Context, tx db.Querier, event liveEvent) (*string, error) {
	var previous *string
	err := tx.QueryRow(ctx, `SELECT assignee_user_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, event.ConversationID, event.OrgID).Scan(&previous)
	return previous, err
}

func (runtimeRepository) assignConversation(ctx context.Context, tx db.Querier, in assignmentWrite) error {
	_, err := tx.Exec(ctx, `UPDATE conversations SET assignee_user_id=$3::uuid,human_takeover=true WHERE id=$1::uuid AND org_id=$2::uuid`, in.ConversationID, in.OrganizationID, in.UserID)
	return err
}

func (runtimeRepository) recordAssignment(ctx context.Context, tx db.Querier, in assignmentWrite) error {
	_, err := tx.Exec(ctx, `INSERT INTO conversation_assignment_events(org_id,conversation_id,previous_user_id,assigned_user_id,actor_user_id,source) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,$4::uuid,NULL,'automation')`, in.OrganizationID, in.ConversationID, in.PreviousUserID, in.UserID)
	return err
}

func (runtimeRepository) markEscalated(ctx context.Context, tx db.Querier, in assignmentWrite) error {
	_, err := tx.Exec(ctx, `UPDATE conversations SET status='needs_attention',human_takeover=true,assignee_user_id=COALESCE(NULLIF($3,'')::uuid,assignee_user_id),resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`, in.ConversationID, in.OrganizationID, in.UserID)
	return err
}

func (runtimeRepository) createEscalation(ctx context.Context, tx db.Querier, in escalationWrite) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO conversation_escalations(org_id,conversation_id,source_message_id,reason,sla_due_at,workflow_run_id) VALUES($1::uuid,$2::uuid,$3::uuid,$4,CASE WHEN $5>0 THEN now()+($5*interval '1 minute') ELSE NULL END,$6::uuid) RETURNING id::text`, in.OrganizationID, in.ConversationID, in.SourceMessageID, in.Reason, in.SLAMinutes, in.RunID).Scan(&id)
	return id, err
}

func (runtimeRepository) createOrFindLead(ctx context.Context, tx db.Querier, in leadWrite) (string, bool, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO leads(org_id,title,contact_name,contact_email,company,currency,owner_user_id,conversation_id,created_by) VALUES($1::uuid,$2,$3,$4,'','USD',NULLIF($5,'')::uuid,$6::uuid,NULL) ON CONFLICT(org_id,conversation_id) WHERE conversation_id IS NOT NULL AND stage NOT IN ('won','lost') DO NOTHING RETURNING id::text`, in.OrganizationID, in.Title, in.ContactName, in.ContactEmail, in.OwnerID, in.ConversationID).Scan(&id)
	created := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT id::text FROM leads WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND stage NOT IN ('won','lost')`, in.OrganizationID, in.ConversationID).Scan(&id)
	}
	return id, created, err
}

func (runtimeRepository) recordLeadCreated(ctx context.Context, tx db.Querier, in leadWrite, leadID string) error {
	_, err := tx.Exec(ctx, `INSERT INTO lead_events(org_id,lead_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULL,'created',jsonb_build_object('source','automation','workflow_run_id',$3::text))`, in.OrganizationID, leadID, in.RunID)
	return err
}
