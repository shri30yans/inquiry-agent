package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type Runtime struct{ database *db.DB }

func NewRuntime(database *db.DB) (*Runtime, error) {
	if database == nil {
		return nil, errors.New("workflows: database is required")
	}
	return &Runtime{database: database}, nil
}

type liveEvent struct {
	OrgID           string
	WorkflowID      string
	VersionID       string
	SourceMessageID string
	ConversationID  string
	DefinitionJSON  []byte
	Channel         string
	Subject         string
	Body            string
	FromName        string
	FromAddress     string
}

type actionTrace struct {
	Key    string        `json:"key"`
	Type   string        `json:"type"`
	Status string        `json:"status"`
	Output *actionOutput `json:"output,omitempty"`
	Error  string        `json:"error,omitempty"`
}

type actionOutput struct {
	AssigneeUserID *string `json:"assignee_user_id,omitempty"`
	Changed        *bool   `json:"changed,omitempty"`
	EscalationID   *string `json:"escalation_id,omitempty"`
	Reason         *string `json:"reason,omitempty"`
	SLAMinutes     *int    `json:"sla_minutes,omitempty"`
	LeadID         *string `json:"lead_id,omitempty"`
	Created        *bool   `json:"created,omitempty"`
}

type workflowTrace struct {
	Branch                string            `json:"branch"`
	Conditions            []ConditionResult `json:"conditions"`
	Actions               []actionTrace     `json:"actions,omitempty"`
	TransactionRolledBack bool              `json:"transaction_rolled_back,omitempty"`
}

// RunPending executes active inbound-message automations for messages received
// since each automation last became active; messages that arrived while it was
// paused are not processed late. Runs and their internal database actions
// commit together, so a retry cannot repeat a committed action. One event's
// failure does not stop the others; all failures are returned together.
func (r *Runtime) RunPending(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.database.Querier().Query(ctx, `SELECT w.org_id::text,w.id::text,v.id::text,m.id::text,c.id::text,v.definition::text,m.channel,m.subject,m.body_text,COALESCE(m.from_name,''),COALESCE(m.from_addr::text,'') FROM workflows w JOIN organizations tenant ON tenant.id=w.org_id AND tenant.status='active' JOIN workflow_versions v ON v.id=w.current_version_id AND v.org_id=w.org_id AND v.status='published' JOIN messages m ON m.org_id=w.org_id AND m.direction='inbound' AND m.received_at>=GREATEST(v.published_at,COALESCE(w.active_since,v.published_at)) JOIN conversations c ON c.id=m.conversation_id AND c.org_id=m.org_id WHERE w.status='active' AND NOT EXISTS(SELECT 1 FROM workflow_runs wr WHERE wr.org_id=w.org_id AND wr.workflow_id=w.id AND wr.source_message_id=m.id AND wr.mode='live') ORDER BY m.received_at,w.id LIMIT $1`, limit)
	if err != nil {
		return 0, err
	}
	events := make([]liveEvent, 0, limit)
	for rows.Next() {
		var event liveEvent
		if err := rows.Scan(&event.OrgID, &event.WorkflowID, &event.VersionID, &event.SourceMessageID, &event.ConversationID, &event.DefinitionJSON, &event.Channel, &event.Subject, &event.Body, &event.FromName, &event.FromAddress); err != nil {
			rows.Close()
			return 0, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	processed := 0
	var failures []error
	for _, event := range events {
		if err := ctx.Err(); err != nil {
			return processed, errors.Join(append(failures, err)...)
		}
		if err := r.process(ctx, event); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				continue
			}
			failures = append(failures, fmt.Errorf("workflow %s message %s: %w", event.WorkflowID, event.SourceMessageID, err))
			continue
		}
		processed++
	}
	return processed, errors.Join(failures...)
}

func (r *Runtime) process(ctx context.Context, event liveEvent) error {
	var definition Definition
	if err := json.Unmarshal(event.DefinitionJSON, &definition); err != nil {
		return r.recordFailure(ctx, event, "Published automation definition could not be read.", nil)
	}
	definition, err := NormalizeAndValidate(definition)
	if err != nil {
		return r.recordFailure(ctx, event, "Published automation definition is no longer valid.", nil)
	}
	evaluation := Evaluate(definition, Input{Channel: event.Channel, Subject: event.Subject, Body: event.Body})
	inputJSON, err := json.Marshal(Input{Channel: event.Channel, Subject: event.Subject, Body: truncate(event.Body, 4000)})
	if err != nil {
		return err
	}
	if !evaluation.ShouldRun {
		traceJSON, marshalErr := json.Marshal(workflowTrace{Branch: evaluation.Branch, Conditions: evaluation.Conditions})
		if marshalErr != nil {
			return marshalErr
		}
		return r.insertRun(ctx, event, "skipped", event.DefinitionJSON, inputJSON, traceJSON, "")
	}
	trace := make([]actionTrace, 0, len(evaluation.Actions))
	err = r.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var runID string
		if err := tx.QueryRow(ctx, `INSERT INTO workflow_runs(org_id,workflow_id,workflow_version_id,source_message_id,conversation_id,mode,status,definition_snapshot,input_snapshot,trace) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,'live','completed',$6::jsonb,$7::jsonb,'{}'::jsonb) RETURNING id::text`, event.OrgID, event.WorkflowID, event.VersionID, event.SourceMessageID, event.ConversationID, string(event.DefinitionJSON), string(inputJSON)).Scan(&runID); err != nil {
			return err
		}
		for _, action := range evaluation.Actions {
			output, err := r.executeAction(ctx, tx, event, runID, action)
			if err != nil {
				trace = append(trace, actionTrace{Key: action.Key, Type: action.Type, Status: "failed", Error: actionError(err)})
				return err
			}
			trace = append(trace, actionTrace{Key: action.Key, Type: action.Type, Status: "succeeded", Output: output})
		}
		traceJSON, err := json.Marshal(workflowTrace{Branch: evaluation.Branch, Conditions: evaluation.Conditions, Actions: trace})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE workflow_runs SET trace=$2::jsonb WHERE id=$1::uuid`, runID, string(traceJSON))
		return err
	})
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return err
	}
	for i := range trace {
		if trace[i].Status == "succeeded" {
			trace[i].Status = "rolled_back"
			trace[i].Output = nil
		}
	}
	traceJSON, _ := json.Marshal(workflowTrace{Branch: evaluation.Branch, Conditions: evaluation.Conditions, Actions: trace, TransactionRolledBack: true})
	return r.recordFailure(ctx, event, actionError(err), traceJSON)
}

func (r *Runtime) insertRun(ctx context.Context, event liveEvent, status string, definition, input, trace []byte, detail string) error {
	_, err := r.database.Querier().Exec(ctx, `INSERT INTO workflow_runs(org_id,workflow_id,workflow_version_id,source_message_id,conversation_id,mode,status,definition_snapshot,input_snapshot,trace,error_detail) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,'live',$6,$7::jsonb,$8::jsonb,$9::jsonb,NULLIF($10,'')) ON CONFLICT(org_id,workflow_id,source_message_id) WHERE source_message_id IS NOT NULL AND mode='live' DO NOTHING`, event.OrgID, event.WorkflowID, event.VersionID, event.SourceMessageID, event.ConversationID, status, string(definition), string(input), string(trace), detail)
	return err
}

func (r *Runtime) recordFailure(ctx context.Context, event liveEvent, detail string, trace []byte) error {
	if trace == nil {
		trace = []byte(`{}`)
	}
	input, _ := json.Marshal(Input{Channel: event.Channel, Subject: event.Subject, Body: truncate(event.Body, 4000)})
	return r.insertRun(ctx, event, "failed", event.DefinitionJSON, input, trace, detail)
}

func actionError(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	for _, safe := range []string{"automation assignee is not an active workspace member", "conversation is no longer available", "automation could not create a lead"} {
		if strings.Contains(text, safe) {
			return safe
		}
	}
	return "Action failed. Review the automation and workspace data, then retry the run."
}

func (r *Runtime) executeAction(ctx context.Context, tx db.Querier, event liveEvent, runID string, action Action) (*actionOutput, error) {
	switch action.Type {
	case "assign_conversation":
		if err := validateActiveMember(ctx, tx, event.OrgID, action.UserID); err != nil {
			return nil, err
		}
		var previous *string
		if err := tx.QueryRow(ctx, `SELECT assignee_user_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, event.ConversationID, event.OrgID).Scan(&previous); err != nil {
			return nil, errors.New("conversation is no longer available")
		}
		_, err := tx.Exec(ctx, `UPDATE conversations SET assignee_user_id=$3::uuid,human_takeover=true WHERE id=$1::uuid AND org_id=$2::uuid`, event.ConversationID, event.OrgID, action.UserID)
		if err != nil {
			return nil, err
		}
		if previous == nil || *previous != action.UserID {
			_, err = tx.Exec(ctx, `INSERT INTO conversation_assignment_events(org_id,conversation_id,previous_user_id,assigned_user_id,actor_user_id,source) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,$4::uuid,NULL,'automation')`, event.OrgID, event.ConversationID, deref(previous), action.UserID)
			if err != nil {
				return nil, err
			}
		}
		changed := previous == nil || *previous != action.UserID
		return &actionOutput{AssigneeUserID: stringValue(action.UserID), Changed: &changed}, nil
	case "escalate_conversation":
		if action.UserID != "" {
			if err := validateActiveMember(ctx, tx, event.OrgID, action.UserID); err != nil {
				return nil, err
			}
		}
		var previous *string
		if err := tx.QueryRow(ctx, `SELECT assignee_user_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, event.ConversationID, event.OrgID).Scan(&previous); err != nil {
			return nil, errors.New("conversation is no longer available")
		}
		if _, err := tx.Exec(ctx, `UPDATE conversations SET status='needs_attention',human_takeover=true,assignee_user_id=COALESCE(NULLIF($3,'')::uuid,assignee_user_id),resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`, event.ConversationID, event.OrgID, action.UserID); err != nil {
			return nil, err
		}
		if action.UserID != "" && (previous == nil || *previous != action.UserID) {
			if _, err := tx.Exec(ctx, `INSERT INTO conversation_assignment_events(org_id,conversation_id,previous_user_id,assigned_user_id,actor_user_id,source) VALUES($1::uuid,$2::uuid,NULLIF($3,'')::uuid,$4::uuid,NULL,'automation')`, event.OrgID, event.ConversationID, deref(previous), action.UserID); err != nil {
				return nil, err
			}
		}
		var escalationID string
		err := tx.QueryRow(ctx, `INSERT INTO conversation_escalations(org_id,conversation_id,source_message_id,reason,sla_due_at,workflow_run_id) VALUES($1::uuid,$2::uuid,$3::uuid,$4,CASE WHEN $5>0 THEN now()+($5*interval '1 minute') ELSE NULL END,$6::uuid) RETURNING id::text`, event.OrgID, event.ConversationID, event.SourceMessageID, action.Reason, action.SLAMinutes, runID).Scan(&escalationID)
		return &actionOutput{EscalationID: stringValue(escalationID), Reason: stringValue(action.Reason), SLAMinutes: intValue(action.SLAMinutes)}, err
	case "create_lead":
		if action.UserID != "" {
			if err := validateActiveMember(ctx, tx, event.OrgID, action.UserID); err != nil {
				return nil, err
			}
		}
		contactName, contactEmail := strings.TrimSpace(event.FromName), ""
		if address, err := mail.ParseAddress(event.FromAddress); err == nil && address.Address == event.FromAddress {
			contactEmail = event.FromAddress
		}
		var leadID string
		err := tx.QueryRow(ctx, `INSERT INTO leads(org_id,title,contact_name,contact_email,company,currency,owner_user_id,conversation_id,created_by) VALUES($1::uuid,$2,$3,$4,'','USD',NULLIF($5,'')::uuid,$6::uuid,NULL) ON CONFLICT(org_id,conversation_id) WHERE conversation_id IS NOT NULL AND stage NOT IN ('won','lost') DO NOTHING RETURNING id::text`, event.OrgID, action.Title, contactName, contactEmail, action.UserID, event.ConversationID).Scan(&leadID)
		created := err == nil
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `SELECT id::text FROM leads WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND stage NOT IN ('won','lost')`, event.OrgID, event.ConversationID).Scan(&leadID)
		}
		if err != nil {
			return nil, fmt.Errorf("automation could not create a lead: %w", err)
		}
		if created {
			if _, err := tx.Exec(ctx, `INSERT INTO lead_events(org_id,lead_id,actor_user_id,kind,details) VALUES($1::uuid,$2::uuid,NULL,'created',jsonb_build_object('source','automation','workflow_run_id',$3::text))`, event.OrgID, leadID, runID); err != nil {
				return nil, err
			}
		}
		return &actionOutput{LeadID: stringValue(leadID), Created: &created}, nil
	default:
		return nil, fmt.Errorf("unsupported automation action %q", action.Type)
	}
}

func stringValue(value string) *string { return &value }
func intValue(value int) *int          { return &value }

func validateActiveMember(ctx context.Context, tx db.Querier, org, user string) error {
	var active bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active')`, org, user).Scan(&active); err != nil {
		return err
	}
	if !active {
		return errors.New("automation assignee is not an active workspace member")
	}
	return nil
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
