package website

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type WebsiteSession struct {
	ID             string    `json:"session_id"`
	Token          string    `json:"token"`
	ConversationID string    `json:"conversation_id"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type WebsiteSessionScope struct {
	SessionID      string    `json:"session_id"`
	VisitorID      string    `json:"-"`
	OrganizationID string    `json:"-"`
	AccountID      string    `json:"account_id"`
	ConversationID string    `json:"conversation_id"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type WebsiteMessage struct {
	ID             string          `json:"id"`
	Direction      string          `json:"direction"`
	Kind           string          `json:"kind"`
	Body           string          `json:"body"`
	ContactRequest *ContactRequest `json:"contact_request,omitempty"`
	State          string          `json:"state,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

type ContactRequest struct {
	Fields              []string             `json:"fields"`
	RequiredFields      []string             `json:"required_fields"`
	QualificationFields []QualificationField `json:"qualification_fields,omitempty"`
	State               string               `json:"state"`
}

type QualificationField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

type WebsiteMessagePage struct {
	Messages         []WebsiteMessage `json:"messages"`
	NextCursor       string           `json:"next_cursor,omitempty"`
	HasVerifiedEmail bool             `json:"has_verified_email"`
	EmailOptedIn     bool             `json:"email_opted_in"`
}

// WebsiteService owns visitor session, inbound message, and visitor read
// persistence. It never accepts an email address or phone number as identity.
type TransactionRunner interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

// ConversationIngest is the website domain's complete conversation boundary.
type ConversationIngest interface {
	Ingest(context.Context, db.Querier, conversations.IngestInput) (conversations.IngestResult, error)
	LinkContact(context.Context, db.Querier, string, string, conversations.ContactIdentifier) error
	StoreSystemMessage(context.Context, db.Querier, conversations.SystemMessageInput) (string, error)
}

// SelfReportedContacts keeps visitor supplied contact values behind the
// contacts domain's validated public use case.
type SelfReportedContacts interface {
	SaveSelfReportedWebsiteFields(context.Context, string, string, string, contacts.SelfReportedWebsiteFields) (string, error)
}

// ConversationEmail queues encrypted email using the caller's transaction.
type ConversationEmail interface {
	EnqueueWebsiteConversation(context.Context, db.Querier, string, string, string, string) (string, error)
	EnqueueWebsiteReply(context.Context, db.Querier, string, string, string) (string, error)
	WebsiteEmailStatus(context.Context, string) (string, bool, error)
}

// ContactCaptureRule is the handling decision used by the website channel.
type ContactCaptureRule interface {
	FieldsForHandoff(context.Context, string, bool, []string, bool, bool) ([]string, error)
	QualificationFields(requested, stored []string, knownIdentity, alreadyRequested bool) []string
}

type WebsiteService struct {
	q              db.Querier
	tx             TransactionRunner
	clk            clock.Clock
	allowLocalHTTP bool
	ingest         ConversationIngest
	contacts       SelfReportedContacts
	captureRule    ContactCaptureRule
	email          ConversationEmail
}

func (s *WebsiteService) SetConversationEmail(queue ConversationEmail) { s.email = queue }

func NewService(q db.Querier, tx TransactionRunner, clk clock.Clock, ingest ConversationIngest, contactAPI SelfReportedContacts, captureRule ContactCaptureRule, allowLocalHTTP ...bool) (*WebsiteService, error) {
	if q == nil || tx == nil || clk == nil || ingest == nil || contactAPI == nil || captureRule == nil {
		return nil, errors.New("website: website service needs database, transactions, and clock")
	}
	localHTTP := len(allowLocalHTTP) > 0 && allowLocalHTTP[0]
	return &WebsiteService{q: q, tx: tx, clk: clk, allowLocalHTTP: localHTTP, ingest: ingest, contacts: contactAPI, captureRule: captureRule}, nil
}

// CheckOrigin verifies a channel's current active state and allowlist. It is
// suitable for browser preflight requests that do not carry a visitor token.
func (s *WebsiteService) CheckOrigin(ctx context.Context, accountID, origin string) error {
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return ErrWebsiteOriginDenied
	}
	settings, err := s.activeWebsiteSettings(ctx, accountID)
	if err != nil {
		return err
	}
	return websiteSettingsAllowOrigin(settings, canonical, s.allowLocalHTTP)
}

// WidgetConfig returns only public presentation values and only for an active
// channel whose allowlist includes origin. Callers must not cache this response
// across origins or channel-setting changes.
func (s *WebsiteService) WidgetConfig(ctx context.Context, accountID, origin string) (WebsiteWidgetConfig, error) {
	canonical, err := normalizeWebsiteOrigin(origin, s.allowLocalHTTP)
	if err != nil {
		return WebsiteWidgetConfig{}, ErrWebsiteOriginDenied
	}
	settings, err := s.activeWebsiteSettings(ctx, accountID)
	if err != nil {
		return WebsiteWidgetConfig{}, err
	}
	if err := websiteSettingsAllowOrigin(settings, canonical, s.allowLocalHTTP); err != nil {
		return WebsiteWidgetConfig{}, err
	}
	var websiteSettings WebsiteSettings
	if err := json.Unmarshal(settings, &websiteSettings); err != nil || websiteSettings.Widget == nil {
		return WebsiteWidgetConfig{}, ErrWebsiteWidgetConfig
	}
	widget := *websiteSettings.Widget
	if err := normalizeWebsiteWidgetSettings(&widget); err != nil {
		return WebsiteWidgetConfig{}, ErrWebsiteWidgetConfig
	}
	capture := websiteSettings.ContactCapture
	if capture == "" {
		capture = "when_needed"
	}
	if capture != "when_needed" && capture != "before_chat" {
		return WebsiteWidgetConfig{}, ErrWebsiteWidgetConfig
	}
	websiteSettings.ContactCapture = capture
	if err := normalizeWebsiteContactFields(&websiteSettings); err != nil {
		return WebsiteWidgetConfig{}, ErrWebsiteWidgetConfig
	}
	return WebsiteWidgetConfig{WebsiteWidgetSettings: widget, ContactCapture: capture, ContactFields: websiteSettings.ContactFields}, nil
}

func (s *WebsiteService) activeWebsiteSettings(ctx context.Context, accountID string) ([]byte, error) {
	var settings []byte
	err := s.q.QueryRow(ctx, `SELECT a.settings FROM channel_accounts a JOIN organizations o ON o.id=a.org_id
		WHERE a.id=$1::uuid AND a.channel='website' AND a.provider=$2 AND a.status='active' AND o.status='active'`, accountID, websiteProvider).Scan(&settings)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrWebsiteOriginDenied
	}
	if err != nil {
		return nil, fmt.Errorf("website: load active website channel settings: %w", err)
	}
	return settings, nil
}
