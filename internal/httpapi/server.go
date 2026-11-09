package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/accounts"
	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/analytics"
	"github.com/zyphrlabs/inquiry-agent/internal/app"
	"github.com/zyphrlabs/inquiry-agent/internal/channels"
	"github.com/zyphrlabs/inquiry-agent/internal/channelsync"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/health"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/invites"
	"github.com/zyphrlabs/inquiry-agent/internal/knowledge"
	"github.com/zyphrlabs/inquiry-agent/internal/leads"
	"github.com/zyphrlabs/inquiry-agent/internal/notifications"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/presence"
	"github.com/zyphrlabs/inquiry-agent/internal/templates"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
	"github.com/zyphrlabs/inquiry-agent/internal/workflowbuilder"
	"github.com/zyphrlabs/inquiry-agent/internal/workflows"
)

type Server struct {
	agentTester         *agents.Service
	agentManager        *agents.AgentManager
	handlingRepo        handlingPolicies
	handlingEscalations handlingEscalations
	website             *website.WebsiteService
	notes               *conversations.NoteService
	id                  *identity.Service
	accounts            *accounts.Service
	invites             *invites.Service
	presence            *presence.Service
	contactService      *contacts.Service
	analyticsRepo       analyticsReader
	leadService         *leads.Service
	channelRepo         channelStore
	knowledgeRepo       knowledgeStore
	workflowRepo        workflowManagementStore
	notificationRepo    notificationStore
	outbound            app.OutboundService
	savedViewRepo       savedViewStore
	verifier            identity.TokenVerifier
	cfg                 config.Config
	box                 *secrets.Registry
	files               blobstore.Store
	attachments         *delivery.AttachmentService
	emailSync           *channelsync.EmailSyncer
	replies             *delivery.ReplyCoordinator
	emailDeps           email.Deps
	workflowBuilder     workflowGenerator
	templateService     *templates.Service
	health              *health.Service
	workflowRuntime     *workflows.Runtime
	conversationInbox   *conversations.Inbox
	log                 *observability.Logger
	limits              *requestLimits
}

type handlingPolicies interface {
	List(context.Context, string) ([]handling.Policy, error)
	HandoffForAgent(context.Context, string, string) (string, error)
	Create(context.Context, string, string, handling.PolicyInput) (handling.Policy, error)
	Update(context.Context, string, string, string, handling.PolicyInput) (handling.Policy, error)
	AssignDefault(context.Context, string, string, string, string) error
}

type handlingEscalations interface {
	ListRules(context.Context, string) ([]handling.EscalationRule, error)
	CreateRule(context.Context, string, handling.EscalationRuleInput) (string, error)
	DeleteRule(context.Context, string, string) error
	Queue(context.Context, string, string) ([]handling.EscalationItem, error)
	TakeOver(context.Context, string, string, string, string, *string, int) (string, error)
}

type workflowGenerator interface {
	Generate(context.Context, string, string, []string) (workflowbuilder.Result, error)
}

// These interfaces live at the HTTP composition boundary because it consumes
// these read/write capabilities. Domain services own their own interfaces.
type analyticsReader interface {
	Report(ctx context.Context, org string, days int) (analytics.Report, error)
}

type channelStore interface {
	List(ctx context.Context, org string) ([]channels.Account, error)
	Get(ctx context.Context, org, id string) (channels.Account, error)
	Create(ctx context.Context, org string, in channels.NewAccount) (string, error)
	Update(ctx context.Context, org, id string, in channels.UpdateAccount) error
	Credentials(ctx context.Context, id string) (map[string]string, error)
	SetCredential(ctx context.Context, org, id, key, ciphertext string) error
	RecordVerification(ctx context.Context, org, id, channel, part string, detail error) error
}

type knowledgeStore interface {
	List(ctx context.Context, org string) ([]knowledge.Item, error)
	Create(ctx context.Context, org, actor string, in knowledge.Input) (string, error)
	Update(ctx context.Context, org, id, actor string, in knowledge.Input) error
	Publish(ctx context.Context, org, id, actor string) error
	Archive(ctx context.Context, org, id, actor string) error
	Get(ctx context.Context, org, id string) (knowledge.Item, error)
	Search(ctx context.Context, org, query string, limit int) ([]knowledge.Chunk, error)
	ListUnanswered(ctx context.Context, org string) ([]knowledge.UnansweredQuestion, error)
	DismissUnanswered(ctx context.Context, org, id string) error
	ResolveUnanswered(ctx context.Context, org, id, actor, answer string) (string, error)
}

type workflowManagementStore interface {
	Get(ctx context.Context, org, id string) (workflows.Summary, error)
	List(ctx context.Context, org string, limit, offset int) ([]workflows.Summary, bool, error)
	Create(ctx context.Context, org, actor, name, description string, definition []byte, checksum string) (string, error)
	Update(ctx context.Context, org, id, actor, name, description string, definition []byte, checksum string) error
	Publish(ctx context.Context, org, id, actor string) error
	SetStatus(ctx context.Context, org, id, status string) error
	Draft(ctx context.Context, org, id string) (workflows.Definition, bool, error)
	Runs(ctx context.Context, org, id string) ([]workflows.RunSummary, error)
}

type notificationStore interface {
	List(ctx context.Context, orgID, userID string) ([]notifications.Notification, error)
	MarkRead(ctx context.Context, orgID, userID, id string) error
}

type savedViewStore interface {
	List(ctx context.Context, org, scope, user string) ([]conversations.View, error)
	Create(ctx context.Context, org, scope, name, visibility, user string, filters json.RawMessage) (string, error)
	Delete(ctx context.Context, org, id, user string, isAdmin bool) error
}

func New(ready app.API) (*Server, error) {
	if ready.Identity == nil || ready.Accounts == nil || ready.Invites == nil || ready.Verifier == nil || ready.ConversationInbox == nil || ready.Presence == nil {
		return nil, errors.New("httpapi: application dependencies are incomplete")
	}
	return &Server{agentTester: ready.AgentTester, agentManager: ready.AgentManager, handlingRepo: ready.HandlingRepo,
		handlingEscalations: ready.HandlingEscalations, website: ready.Website, notes: ready.Notes,
		conversationInbox: ready.ConversationInbox, id: ready.Identity, accounts: ready.Accounts, invites: ready.Invites, presence: ready.Presence, contactService: ready.ContactService,
		analyticsRepo: ready.Analytics, leadService: ready.LeadService, channelRepo: ready.ChannelRepo,
		knowledgeRepo: ready.KnowledgeRepo, workflowRepo: ready.WorkflowRepo, notificationRepo: ready.NotificationRepo, outbound: ready.Outbound,
		savedViewRepo: ready.SavedViewRepo, verifier: ready.Verifier, cfg: ready.Config, box: ready.Box,
		files: ready.Files, attachments: ready.Attachments, emailSync: ready.EmailSync, replies: ready.Replies,
		emailDeps: ready.EmailDeps, workflowBuilder: ready.WorkflowBuilder, templateService: ready.TemplateService,
		health: ready.Health, workflowRuntime: ready.WorkflowRuntime, log: ready.Logger, limits: newRequestLimits()}, nil
}
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, healthResponse{OK: true}) })
	m.Handle("POST /api/account/session", s.auth(http.HandlerFunc(s.accountSession)))
	m.Handle("POST /api/account/select", s.auth(http.HandlerFunc(s.selectAccount)))
	m.HandleFunc("POST /api/invitations/preview", s.previewInvitation)
	m.Handle("POST /api/invitations/accept", s.auth(http.HandlerFunc(s.acceptInvitation)))
	m.Handle("GET /api/team", s.workspace(s.team))
	m.Handle("GET /api/workspace-health", s.workspace(s.workspaceHealth))
	m.Handle("POST /api/invite-links", s.workspace(s.createInviteLink))
	m.Handle("DELETE /api/invite-links/{id}", s.workspace(s.revokeInviteLink))
	m.Handle("PATCH /api/members/{userID}", s.workspace(s.changeMemberRole))
	m.Handle("DELETE /api/members/{userID}", s.workspace(s.removeMember))
	m.Handle("/api/", s.auth(s.apiRoutes()))
	m.Handle("/public/v1/", s.websiteRoutes())
	m.Handle("/public/widget/", widgetAssets())
	return m
}

// requestOrg is the workspace a request targets: ?org=, or the principal's
// first workspace when omitted. Callers must still check membership.
func requestOrg(p identity.Principal, r *http.Request) string {
	if org := r.URL.Query().Get("org"); org != "" {
		return org
	}
	if ids := p.OrgIDs(); len(ids) > 0 {
		return ids[0]
	}
	return ""
}

// workspace authenticates tenant routes outside the main API route table.
func (s *Server) workspace(h func(http.ResponseWriter, *http.Request, string)) http.Handler {
	return s.auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		org := requestOrg(principal(r), r)
		if !principal(r).IsMemberOf(org) {
			writeError(w, http.StatusForbidden, "organization access denied")
			return
		}
		h(w, r, org)
	}))
}
