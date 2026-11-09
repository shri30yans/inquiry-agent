package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"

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
	repository := runtimeRepository{}
	events, err := repository.pendingEvents(ctx, r.database.Querier(), limit)
	if err != nil {
		return 0, err
	}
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
	repository := runtimeRepository{}
	err = r.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		runID, err := repository.createRun(ctx, tx, event, inputJSON)
		if err != nil {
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
		return repository.updateTrace(ctx, tx, runID, traceJSON)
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
	return (runtimeRepository{}).insertRun(ctx, r.database.Querier(), workflowRunWrite{Event: event, Status: status, Definition: definition, Input: input, Trace: trace, Detail: detail})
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
		repository := runtimeRepository{}
		previous, err := repository.lockAssignee(ctx, tx, event)
		if err != nil {
			return nil, errors.New("conversation is no longer available")
		}
		if err := repository.assignConversation(ctx, tx, assignmentWrite{OrganizationID: event.OrgID, ConversationID: event.ConversationID, UserID: action.UserID}); err != nil {
			return nil, err
		}
		if previous == nil || *previous != action.UserID {
			if err := repository.recordAssignment(ctx, tx, assignmentWrite{OrganizationID: event.OrgID, ConversationID: event.ConversationID, UserID: action.UserID, PreviousUserID: deref(previous)}); err != nil {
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
		repository := runtimeRepository{}
		previous, err := repository.lockAssignee(ctx, tx, event)
		if err != nil {
			return nil, errors.New("conversation is no longer available")
		}
		if err := repository.markEscalated(ctx, tx, assignmentWrite{OrganizationID: event.OrgID, ConversationID: event.ConversationID, UserID: action.UserID}); err != nil {
			return nil, err
		}
		if action.UserID != "" && (previous == nil || *previous != action.UserID) {
			if err := repository.recordAssignment(ctx, tx, assignmentWrite{OrganizationID: event.OrgID, ConversationID: event.ConversationID, UserID: action.UserID, PreviousUserID: deref(previous)}); err != nil {
				return nil, err
			}
		}
		escalationID, err := repository.createEscalation(ctx, tx, escalationWrite{OrganizationID: event.OrgID, ConversationID: event.ConversationID, SourceMessageID: event.SourceMessageID, Reason: action.Reason, SLAMinutes: action.SLAMinutes, RunID: runID})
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
		leadInput := leadWrite{OrganizationID: event.OrgID, Title: action.Title, ContactName: contactName, ContactEmail: contactEmail, OwnerID: action.UserID, ConversationID: event.ConversationID, RunID: runID}
		leadID, created, err := (runtimeRepository{}).createOrFindLead(ctx, tx, leadInput)
		if err != nil {
			return nil, fmt.Errorf("automation could not create a lead: %w", err)
		}
		if created {
			if err := (runtimeRepository{}).recordLeadCreated(ctx, tx, leadInput, leadID); err != nil {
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
	active, err := (runtimeRepository{}).activeMember(ctx, tx, org, user)
	if err != nil {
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
