package runtime

import (
	"context"
	"encoding/json"
)

type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

type ToolResult struct {
	Content   string
	Confirmed bool
	Handoff   bool
	Knowledge []KnowledgeFact
}

// Tool implementations must make side effects idempotent by RequestID.
type Tool interface {
	Definition() ToolDefinition
	Authorize(context.Context, ToolInvocation) error
	Run(context.Context, ToolInvocation) (ToolResult, error)
}

type ToolInvocation struct {
	Call                ToolCall
	OrgID               string
	ActorID             string
	RequestID           string
	ConversationID      string
	SourceMessageID     string
	Simulated           bool
	Candidate           Candidate
	QualificationFields []QualificationField
}

type ToolOutcome struct {
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	State     string `json:"state"` // requested, executed, confirmed, failed, unknown
	Detail    string `json:"detail,omitempty"`
	Simulated bool   `json:"simulated,omitempty"`
}
