package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/analytics"
	"github.com/zyphrlabs/inquiry-agent/internal/channels"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/inbox"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/knowledge"
	"github.com/zyphrlabs/inquiry-agent/internal/leads"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/savedviews"
	"github.com/zyphrlabs/inquiry-agent/internal/workflowbuilder"
	"github.com/zyphrlabs/inquiry-agent/internal/workflows"
)

type Server struct {
	website          *inbox.WebsiteService
	q                db.Querier
	tx               identity.TransactionRunner
	id               *identity.Service
	contactService   *contacts.Service
	analyticsRepo    analyticsReader
	leadService      *leads.Service
	channelRepo      channelStore
	knowledgeRepo    knowledgeStore
	workflowRepo     workflowManagementStore
	notificationRepo notificationStore
	savedViewRepo    savedViewStore
	verifier         identity.TokenVerifier
	cfg              config.Config
	box              *secrets.Registry
	files            blobstore.Store
	emailSync        *inbox.EmailSyncer
	replies          *inbox.ReplyCoordinator
	emailDeps        email.Deps
	workflowBuilder  *workflowbuilder.Builder
	workflowRuntime  *workflows.Runtime
	log              *observability.Logger
	limits           *requestLimits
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
	RecordVerification(ctx context.Context, org, id, channel, part string, detail error) error
}

type knowledgeStore interface {
	List(ctx context.Context, org string) ([]knowledge.Item, error)
	Create(ctx context.Context, org, actor string, in knowledge.Input) (string, error)
	Update(ctx context.Context, org, id, actor string, in knowledge.Input) error
	Publish(ctx context.Context, org, id, actor string) error
	Archive(ctx context.Context, org, id, actor string) error
	Get(ctx context.Context, org, id string) (knowledge.Item, error)
}

type workflowManagementStore interface {
	List(ctx context.Context, org string, limit, offset int) ([]workflows.Summary, bool, error)
	Create(ctx context.Context, org, actor, name, description string, definition []byte, checksum string) (string, error)
	Update(ctx context.Context, org, id, actor, name, description string, definition []byte, checksum string) error
	Publish(ctx context.Context, org, id, actor string) error
	SetStatus(ctx context.Context, org, id, status string) error
	Draft(ctx context.Context, org, id string) (workflows.Definition, bool, error)
	Runs(ctx context.Context, org, id string) ([]workflows.RunSummary, error)
}

type notificationStore interface {
	List(ctx context.Context, orgID, userID string) ([]inbox.Notification, error)
	MarkRead(ctx context.Context, orgID, userID, id string) error
}

type savedViewStore interface {
	List(ctx context.Context, org, scope, user string) ([]savedviews.View, error)
	Create(ctx context.Context, org, scope, name, visibility, user string, filters json.RawMessage) (string, error)
	Delete(ctx context.Context, org, id, user string, isAdmin bool) error
}

func New(database *db.DB, cfg config.Config, log *observability.Logger) (*Server, error) {
	if database == nil {
		return nil, errors.New("httpapi: database is required")
	}
	q, tx := database.Querier(), identity.TransactionRunner(database)
	var box *secrets.Registry
	key, keyErr := cfg.RequireEncryptionKey()
	if keyErr == nil {
		box, keyErr = secrets.NewRegistry(key)
	}
	if keyErr != nil && cfg.Mode != config.ModeDevelopment {
		return nil, keyErr
	}
	repo := identity.NewRepository(tx)
	id, err := identity.NewService(repo, q, tx, clock.Real{}, log)
	if err != nil {
		return nil, err
	}
	deps := email.Deps{
		Limits: email.LimitsFromMail(cfg.Mail),
		Clock:  clock.Real{}, Log: log,
	}
	files, err := blobstore.NewLocal(cfg.Files.Root)
	if err != nil {
		return nil, err
	}
	workflowRuntime, err := workflows.NewRuntime(database)
	if err != nil {
		return nil, err
	}
	workflowRepository, err := workflows.NewPostgresManagementRepository(q, tx)
	if err != nil {
		return nil, err
	}
	emailSync, err := inbox.NewEmailSyncer(database, box, deps, files)
	if err != nil {
		return nil, err
	}
	replies, err := inbox.NewReplyCoordinator(q, tx)
	if err != nil {
		return nil, err
	}
	contactRepository, err := contacts.NewPostgresRepository(q, tx)
	if err != nil {
		return nil, err
	}
	contactService, err := contacts.NewService(contactRepository)
	if err != nil {
		return nil, err
	}
	analyticsRepository, err := analytics.NewPostgresRepository(q)
	if err != nil {
		return nil, err
	}
	analyticsService, err := analytics.NewService(analyticsRepository)
	if err != nil {
		return nil, err
	}
	leadRepository, err := leads.NewPostgresRepository(q, tx)
	if err != nil {
		return nil, err
	}
	leadService, err := leads.NewService(leadRepository)
	if err != nil {
		return nil, err
	}
	channelRepository, err := channels.NewPostgresRepository(q, tx)
	if err != nil {
		return nil, err
	}
	knowledgeRepository, err := knowledge.NewPostgresRepository(q, tx)
	if err != nil {
		return nil, err
	}
	notificationRepository, err := inbox.NewPostgresNotificationRepository(q)
	if err != nil {
		return nil, err
	}
	savedViewRepository, err := savedviews.NewPostgresRepository(q)
	if err != nil {
		return nil, err
	}
	website, err := inbox.NewWebsiteService(q, tx, clock.Real{}, cfg.Mode == config.ModeDevelopment)
	if err != nil {
		return nil, err
	}
	server := &Server{website: website, q: q, tx: tx, id: id, contactService: contactService, analyticsRepo: analyticsService, leadService: leadService, channelRepo: channelRepository, knowledgeRepo: knowledgeRepository, workflowRepo: workflowRepository, notificationRepo: notificationRepository, savedViewRepo: savedViewRepository, cfg: cfg, box: box, files: files, emailSync: emailSync, replies: replies, emailDeps: deps, workflowRuntime: workflowRuntime, log: log, limits: newRequestLimits()}
	if cfg.LLM.APIKey != "" {
		server.workflowBuilder, err = workflowbuilder.New(cfg.LLM)
		if err != nil {
			return nil, err
		}
	}
	server.verifier, err = identity.NewSupabaseTokenVerifier(cfg.Auth)
	if err != nil {
		return nil, err
	}
	return server, nil
}
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, healthResponse{OK: true}) })
	m.Handle("POST /api/signup", s.auth(http.HandlerFunc(s.signup)))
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
