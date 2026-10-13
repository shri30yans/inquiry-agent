package httpapi

import (
	"encoding/json"
	"time"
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

type analyticsResponse struct {
	PeriodDays    int                        `json:"period_days"`
	Conversations analyticsConversationStats `json:"conversations"`
	Escalations   analyticsEscalationStats   `json:"escalations"`
	Drafts        analyticsDraftStats        `json:"drafts"`
	Leads         analyticsLeadStats         `json:"leads"`
}

type analyticsConversationStats struct {
	Active                      int            `json:"active"`
	Open                        int            `json:"open"`
	NeedsAttention              int            `json:"needs_attention"`
	Unassigned                  int            `json:"unassigned"`
	InboundMessages             int            `json:"inbound_messages"`
	InboundByChannel            map[string]int `json:"inbound_by_channel"`
	Resolved                    int            `json:"resolved"`
	AverageFirstResponseMinutes *float64       `json:"average_first_response_minutes"`
	AverageResolutionHours      *float64       `json:"average_resolution_hours"`
}

type analyticsEscalationStats struct {
	Created    int `json:"created"`
	MissedSLAs int `json:"missed_slas"`
}

type analyticsDraftStats struct {
	Created         int      `json:"created"`
	Sent            int      `json:"sent"`
	Edited          int      `json:"edited"`
	Rejected        int      `json:"rejected"`
	SendRatePercent *float64 `json:"send_rate_percent"`
}

type analyticsLeadStats struct {
	Created        int      `json:"created"`
	Won            int      `json:"won"`
	Lost           int      `json:"lost"`
	WinRatePercent *float64 `json:"win_rate_percent"`
}

type assistantSettingsResponse struct {
	Enabled      bool   `json:"enabled"`
	Instructions string `json:"instructions"`
	Mode         string `json:"mode"`
	Configured   bool   `json:"configured"`
	CanManage    *bool  `json:"can_manage,omitempty"`
}

type knowledgeListResponse struct {
	Items     []knowledgeItem `json:"items"`
	CanManage bool            `json:"can_manage"`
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

// sessionResponse describes the signed-in user and the workspaces they can open.
// Signup, login and /me all return it so the browser has one session shape.
type sessionResponse struct {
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
	ID               string                `json:"id"`
	AccountID        string                `json:"account_id"`
	Channel          string                `json:"channel"`
	Subject          string                `json:"subject"`
	Status           string                `json:"status"`
	UnreadCount      int                   `json:"unread_count"`
	HumanTakeover    bool                  `json:"human_takeover"`
	AssigneeUserID   *string               `json:"assignee_user_id"`
	AssigneeName     string                `json:"assignee_name"`
	EscalationReason string                `json:"escalation_reason"`
	EscalationDueAt  *time.Time            `json:"escalation_due_at"`
	Contact          *conversationContact  `json:"contact"`
	Messages         []conversationMessage `json:"messages"`
	Drafts           []assistantDraft      `json:"drafts"`
}
