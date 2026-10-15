package httpapi

import (
	"encoding/json"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/knowledge"
)

type conversationSummary struct {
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
}

type assistantSettingsResponse struct {
	WebsiteInstructions    string `json:"website_instructions"`
	WebsiteReplyMode       string `json:"website_reply_mode"`
	WebsiteHandoffMessage  string `json:"website_handoff_message"`
	EmailInstructions      string `json:"email_instructions"`
	WhatsAppInstructions   string `json:"whatsapp_instructions"`
	EmailReplyMode         string `json:"email_reply_mode"`
	WhatsAppReplyMode      string `json:"whatsapp_reply_mode"`
	EmailHandoffMessage    string `json:"email_handoff_message"`
	WhatsAppHandoffMessage string `json:"whatsapp_handoff_message"`
	Configured             bool   `json:"configured"`
	CanManage              *bool  `json:"can_manage,omitempty"`
}

type knowledgeListResponse struct {
	Items     []knowledge.Item `json:"items"`
	CanManage bool             `json:"can_manage"`
}

type attachmentCreatedResponse struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

type conversationAssignmentResponse struct {
	Status         string  `json:"status"`
	AssigneeUserID *string `json:"assignee_user_id"`
}

type deliveryResponse struct {
	State   string  `json:"state"`
	Warning *string `json:"warning,omitempty"`
}

type sessionUser struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

type healthResponse struct {
	OK bool `json:"ok"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type idResponse struct {
	ID string `json:"id"`
}

type operationResponse struct {
	OK bool `json:"ok"`
}

type idStatusResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type statusResponse struct {
	Status string `json:"status"`
}

type channelVerificationResponse struct {
	Status string `json:"status"`
	Part   string `json:"part"`
}

type channelCreatedResponse struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Provider string `json:"provider,omitempty"`
}

// sessionResponse separates the authenticated person from the current account.
// Workspaces is retained for older clients; new clients use Account exclusively.
type sessionResponse struct {
	Account    *workspaceSummary  `json:"account,omitempty"`
	User       sessionUser        `json:"user"`
	Workspaces []workspaceSummary `json:"workspaces"`
}

type workspaceSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type conversationMessage struct {
	ID                string                   `json:"id"`
	Direction         string                   `json:"direction"`
	Channel           string                   `json:"channel"`
	FromName          string                   `json:"from_name"`
	From              string                   `json:"from"`
	To                []string                 `json:"to"`
	Subject           string                   `json:"subject"`
	BodyText          string                   `json:"body_text"`
	BodyHTML          *string                  `json:"body_html"`
	TemplateName      *string                  `json:"template_name"`
	DeliveryStatus    *string                  `json:"delivery_status"`
	ReconcileRequired bool                     `json:"reconcile_required"`
	Attachments       []conversationAttachment `json:"attachments"`
	SentAt            time.Time                `json:"sent_at"`
	AIGenerated       bool                     `json:"ai_generated"`
}

type conversationAttachment struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Inline      bool   `json:"inline"`
	Status      string `json:"status"`
}

type assistantDraft struct {
	ID                  string          `json:"id"`
	BodyText            string          `json:"body_text"`
	Category            *string         `json:"category"`
	Confidence          *float64        `json:"confidence"`
	Rationale           string          `json:"rationale"`
	UnansweredQuestions []string        `json:"unanswered_questions"`
	KnowledgeContext    json.RawMessage `json:"knowledge_context"`
	CreatedAt           time.Time       `json:"created_at"`
}

// conversationContact is the contact a conversation is linked to.
type conversationContact struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Company     string `json:"company"`
}

type conversationDetail struct {
	ID                        string                `json:"id"`
	AccountID                 string                `json:"account_id"`
	Channel                   string                `json:"channel"`
	WhatsAppServiceWindowOpen bool                  `json:"whatsapp_service_window_open"`
	Subject                   string                `json:"subject"`
	Status                    string                `json:"status"`
	UnreadCount               int                   `json:"unread_count"`
	HumanTakeover             bool                  `json:"human_takeover"`
	AssigneeUserID            *string               `json:"assignee_user_id"`
	AssigneeName              string                `json:"assignee_name"`
	EscalationReason          string                `json:"escalation_reason"`
	EscalationDueAt           *time.Time            `json:"escalation_due_at"`
	Contact                   *conversationContact  `json:"contact"`
	Messages                  []conversationMessage `json:"messages"`
	Drafts                    []assistantDraft      `json:"drafts"`
}
