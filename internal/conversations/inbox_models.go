package conversations

import (
	"encoding/json"
	"time"
)

type ListFilter struct {
	Status, Channel, Assignee, Priority, Sort, Tag, Search, Cursor string
	UnreadOnly                                                     bool
}

type Summary struct {
	ID             string     `json:"id"`
	Channel        string     `json:"channel"`
	Subject        string     `json:"subject"`
	Status         string     `json:"status"`
	UnreadCount    int        `json:"unread_count"`
	LastMessageAt  *time.Time `json:"last_message_at"`
	Preview        string     `json:"preview"`
	ContactName    string     `json:"contact_name"`
	ContactAddress string     `json:"contact_address"`
	AssigneeUserID *string    `json:"assignee_user_id"`
	AssigneeName   string     `json:"assignee_name"`
	Priority       string     `json:"priority"`
	Unread         bool       `json:"unread"`
	Reopened       bool       `json:"reopened"`
}

type Page struct {
	Items      []Summary
	NextCursor string
}

type MessageAttachment struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Inline      bool   `json:"inline"`
	Status      string `json:"status"`
}

type Message struct {
	ID                string              `json:"id"`
	Direction         string              `json:"direction"`
	Channel           string              `json:"channel"`
	FromName          string              `json:"from_name"`
	From              string              `json:"from"`
	To                []string            `json:"to"`
	Subject           string              `json:"subject"`
	BodyText          string              `json:"body_text"`
	BodyHTML          *string             `json:"body_html"`
	TemplateName      *string             `json:"template_name"`
	DeliveryStatus    *string             `json:"delivery_status"`
	ReconcileRequired bool                `json:"reconcile_required"`
	Attachments       []MessageAttachment `json:"attachments"`
	SentAt            time.Time           `json:"sent_at"`
	AIGenerated       bool                `json:"ai_generated"`
}

type Draft struct {
	Source              string          `json:"source"`
	ID                  string          `json:"id"`
	BodyText            string          `json:"body_text"`
	Category            *string         `json:"category"`
	Confidence          *float64        `json:"confidence"`
	Rationale           string          `json:"rationale"`
	UnansweredQuestions []string        `json:"unanswered_questions"`
	KnowledgeContext    json.RawMessage `json:"knowledge_context"`
	CreatedAt           time.Time       `json:"created_at"`
}

type ContactSummary struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Company     string `json:"company"`
}

type Activity struct {
	Kind      string          `json:"kind"`
	ActorName string          `json:"actor_name"`
	Details   json.RawMessage `json:"details"`
	CreatedAt time.Time       `json:"created_at"`
}

type Detail struct {
	ID                        string          `json:"id"`
	AccountID                 string          `json:"account_id"`
	Channel                   string          `json:"channel"`
	WhatsAppServiceWindowOpen bool            `json:"whatsapp_service_window_open"`
	Subject                   string          `json:"subject"`
	Status                    string          `json:"status"`
	Priority                  string          `json:"priority"`
	Reopened                  bool            `json:"reopened"`
	UnreadCount               int             `json:"unread_count"`
	HumanTakeover             bool            `json:"human_takeover"`
	AssigneeUserID            *string         `json:"assignee_user_id"`
	AssigneeName              string          `json:"assignee_name"`
	EscalationReason          string          `json:"escalation_reason"`
	EscalationDueAt           *time.Time      `json:"escalation_due_at"`
	Contact                   *ContactSummary `json:"contact"`
	Messages                  []Message       `json:"messages"`
	Drafts                    []Draft         `json:"drafts"`
	Activity                  []Activity      `json:"activity"`
}

type UpdateInput struct {
	Status         *string `json:"status"`
	AssigneeUserID *string `json:"assignee_user_id"`
	HumanTakeover  *bool   `json:"human_takeover"`
	Priority       *string `json:"priority"`
	ActorID        string  `json:"-"`
}

type UpdateResult struct {
	Status         string  `json:"status"`
	AssigneeUserID *string `json:"assignee_user_id"`
}
