package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/inbox"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/workflowbuilder"
	"github.com/zyphrlabs/inquiry-agent/internal/workflows"
)

type Server struct {
	q               db.Querier
	tx              identity.TransactionRunner
	id              *identity.Service
	verifier        identity.TokenVerifier
	cfg             config.Config
	box             *secrets.Registry
	files           blobstore.Store
	emailSync       *inbox.EmailSyncer
	emailDeps       email.Deps
	workflowBuilder *workflowbuilder.Builder
	workflowRuntime *workflows.Runtime
	log             *observability.Logger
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
	policy := identity.DefaultSessionPolicy()
	if cfg.Auth.SessionTTL > 0 {
		policy.TTL = cfg.Auth.SessionTTL
	}
	id, err := identity.NewService(repo, q, tx, clock.Real{}, log, policy)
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
	emailSync, err := inbox.NewEmailSyncer(database, box, deps, files)
	if err != nil {
		return nil, err
	}
	server := &Server{q: q, tx: tx, id: id, cfg: cfg, box: box, files: files, emailSync: emailSync, emailDeps: deps, workflowRuntime: workflowRuntime, log: log}
	if cfg.LLM.APIKey != "" {
		server.workflowBuilder, err = workflowbuilder.New(cfg.LLM)
		if err != nil {
			return nil, err
		}
	}
	if cfg.Auth.Mode == config.AuthModeSupabase {
		server.verifier, err = identity.NewSupabaseTokenVerifier(cfg.Auth, clock.Real{})
		if err != nil {
			return nil, err
		}
	}
	return server, nil
}
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, healthResponse{OK: true}) })
	m.HandleFunc("POST /api/signup", s.signup)
	m.HandleFunc("POST /api/login", s.login)
	m.HandleFunc("POST /api/logout", s.logout)
	m.HandleFunc("POST /api/invitations/preview", s.previewInvitation)
	m.HandleFunc("POST /api/invitations/signup", s.signupWithInvitation)
	m.Handle("POST /api/invitations/accept", s.auth(http.HandlerFunc(s.acceptInvitation)))
	m.Handle("GET /api/team", s.workspace(s.team))
	m.Handle("GET /api/workspace-health", s.workspace(s.workspaceHealth))
	m.Handle("POST /api/invite-links", s.workspace(s.createInviteLink))
	m.Handle("DELETE /api/invite-links/{id}", s.workspace(s.revokeInviteLink))
	m.Handle("PATCH /api/members/{userID}", s.workspace(s.changeMemberRole))
	m.Handle("DELETE /api/members/{userID}", s.workspace(s.removeMember))
	m.Handle("/api/", s.auth(http.HandlerFunc(s.api)))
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

// workspace authenticates the request, resolves its workspace and requires
// membership before calling h. Pattern-routed handlers use it instead of the
// prefix switch in api.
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

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	path := strings.TrimPrefix(r.URL.Path, "/api")
	org := requestOrg(p, r)
	if _, ok := p.RoleIn(org); !ok && path != "/me" {
		writeError(w, 403, "organization access denied")
		return
	}
	switch {
	case path == "/saved-views" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionSavedViewsManage) {
			return
		}
		s.savedViews(w, r, org)
	case path == "/saved-views" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionSavedViewsManage) {
			return
		}
		s.createSavedView(w, r, org)
	case strings.HasPrefix(path, "/saved-views/") && r.Method == "DELETE":
		if !s.requireAction(w, r, org, identity.ActionSavedViewsManage) {
			return
		}
		s.deleteSavedView(w, r, org, strings.TrimPrefix(path, "/saved-views/"))
	case path == "/analytics" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionAnalyticsRead) {
			return
		}
		s.analytics(w, r, org)
	case path == "/contacts" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionContactsRead) {
			return
		}
		s.contacts(w, r, org)
	case path == "/contacts" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionContactsManage) {
			return
		}
		s.createContact(w, r, org)
	case strings.HasPrefix(path, "/contacts/") && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionContactsRead) {
			return
		}
		s.contact(w, r, org, strings.TrimPrefix(path, "/contacts/"))
	case strings.HasPrefix(path, "/contacts/") && r.Method == "PATCH":
		if !s.requireAction(w, r, org, identity.ActionContactsManage) {
			return
		}
		s.updateContact(w, r, org, strings.TrimPrefix(path, "/contacts/"))
	case path == "/workflows" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionAutomationRead) {
			return
		}
		s.workflows(w, r, org)
	case path == "/workflows/generate" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionAutomationManage) {
			return
		}
		s.generateWorkflow(w, r, org)
	case path == "/workflows" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionAutomationManage) {
			return
		}
		s.createWorkflow(w, r, org)
	case strings.HasPrefix(path, "/workflows/") && strings.HasSuffix(path, "/simulate") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionAutomationRead) {
			return
		}
		s.simulateWorkflow(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/workflows/"), "/simulate"))
	case strings.HasPrefix(path, "/workflows/") && strings.HasSuffix(path, "/retry") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionAutomationManage) {
			return
		}
		parts := strings.Split(strings.Trim(strings.TrimPrefix(path, "/workflows/"), "/"), "/")
		if len(parts) != 4 || parts[1] != "runs" {
			writeError(w, http.StatusNotFound, "workflow run not found")
			return
		}
		s.retryWorkflowRun(w, r, org, parts[0], parts[2])
	case strings.HasPrefix(path, "/workflows/") && strings.HasSuffix(path, "/publish") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionAutomationManage) {
			return
		}
		s.publishWorkflow(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/workflows/"), "/publish"))
	case strings.HasPrefix(path, "/workflows/") && strings.HasSuffix(path, "/runs") && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionAutomationRead) {
			return
		}
		s.workflowRuns(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/workflows/"), "/runs"))
	case strings.HasPrefix(path, "/workflows/") && strings.HasSuffix(path, "/pause") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionAutomationManage) {
			return
		}
		s.setWorkflowStatus(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/workflows/"), "/pause"), "paused")
	case strings.HasPrefix(path, "/workflows/") && strings.HasSuffix(path, "/resume") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionAutomationManage) {
			return
		}
		s.setWorkflowStatus(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/workflows/"), "/resume"), "active")
	case strings.HasPrefix(path, "/workflows/") && r.Method == "PUT":
		if !s.requireAction(w, r, org, identity.ActionAutomationManage) {
			return
		}
		s.updateWorkflow(w, r, org, strings.TrimPrefix(path, "/workflows/"))
	case path == "/notifications" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.notifications(w, r, org)
	case strings.HasPrefix(path, "/notifications/") && strings.HasSuffix(path, "/read") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.markNotificationRead(w, r, org, notificationIDFromPath(path))
	case path == "/me" && r.Method == "GET":
		s.writePrincipalSession(w, r, http.StatusOK, p, sessionUser{ID: p.UserID, Name: p.DisplayName})
	case path == "/channels" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.channels(w, r, org)
	case path == "/channels" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionChannelManage) {
			return
		}
		s.addChannel(w, r, org)
	case path == "/assistant" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.getAssistantSettings(w, r, org)
	case path == "/assistant" && r.Method == "POST":
		s.saveAssistantSettings(w, r, org)
	case path == "/knowledge" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionKnowledgeRead) {
			return
		}
		s.knowledge(w, r, org)
	case path == "/knowledge" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionKnowledgeManage) {
			return
		}
		s.createKnowledge(w, r, org)
	case strings.HasPrefix(path, "/knowledge/") && strings.HasSuffix(path, "/publish") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionKnowledgeManage) {
			return
		}
		s.publishKnowledge(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/knowledge/"), "/publish"))
	case strings.HasPrefix(path, "/knowledge/") && strings.HasSuffix(path, "/archive") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionKnowledgeManage) {
			return
		}
		s.archiveKnowledge(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/knowledge/"), "/archive"))
	case strings.HasPrefix(path, "/knowledge/") && r.Method == "PATCH":
		if !s.requireAction(w, r, org, identity.ActionKnowledgeManage) {
			return
		}
		s.updateKnowledge(w, r, org, strings.TrimPrefix(path, "/knowledge/"))
	case strings.HasPrefix(path, "/drafts/") && strings.HasSuffix(path, "/reject") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionInboxReply) {
			return
		}
		s.rejectAssistantDraft(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/drafts/"), "/reject"))
	case path == "/templates" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.templates(w, r, org)
	case path == "/email-reply-templates" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.emailReplyTemplates(w, r, org)
	case path == "/email-reply-templates" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionChannelManage) {
			return
		}
		s.createEmailReplyTemplate(w, r, org)
	case strings.HasPrefix(path, "/email-reply-templates/") && r.Method == "DELETE":
		if !s.requireAction(w, r, org, identity.ActionChannelManage) {
			return
		}
		s.deleteEmailReplyTemplate(w, r, org, strings.TrimPrefix(path, "/email-reply-templates/"))
	case path == "/members" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.members(w, r, org)
	case path == "/escalation-rules" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.escalationRules(w, r, org)
	case path == "/escalation-rules" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionChannelManage) {
			return
		}
		s.createEscalationRule(w, r, org)
	case strings.HasPrefix(path, "/escalation-rules/") && r.Method == "DELETE":
		if !s.requireAction(w, r, org, identity.ActionChannelManage) {
			return
		}
		s.deleteEscalationRule(w, r, org, strings.TrimPrefix(path, "/escalation-rules/"))
	case path == "/templates" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionChannelManage) {
			return
		}
		s.createTemplate(w, r, org)
	case strings.HasPrefix(path, "/templates/") && r.Method == "DELETE":
		if !s.requireAction(w, r, org, identity.ActionChannelManage) {
			return
		}
		s.deleteTemplate(w, r, org, strings.TrimPrefix(path, "/templates/"))
	case strings.HasPrefix(path, "/channels/") && r.Method == "PATCH":
		if !s.requireAction(w, r, org, identity.ActionChannelManage) {
			return
		}
		s.updateChannel(w, r, org, strings.TrimPrefix(path, "/channels/"))
	case strings.HasPrefix(path, "/channels/") && strings.HasSuffix(path, "/verify") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionChannelManage) {
			return
		}
		s.verifyChannel(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/channels/"), "/verify"))
	case strings.HasPrefix(path, "/channels/") && strings.HasSuffix(path, "/sync") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.syncEmail(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/channels/"), "/sync"))
	case strings.HasPrefix(path, "/messages/") && strings.HasSuffix(path, "/reconcile") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionInboxReply) {
			return
		}
		s.reconcileDelivery(w, r, org, strings.TrimSuffix(strings.TrimPrefix(path, "/messages/"), "/reconcile"))
	case strings.HasPrefix(path, "/attachments/") && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.downloadAttachment(w, r, org, strings.TrimPrefix(path, "/attachments/"))
	case path == "/leads" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionPipelineRead) {
			return
		}
		s.leads(w, r, org)
	case path == "/leads" && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionPipelineWrite) {
			return
		}
		s.createLead(w, r, org)
	case strings.HasPrefix(path, "/leads/") && r.Method == "PATCH":
		if !s.requireAction(w, r, org, identity.ActionPipelineWrite) {
			return
		}
		s.updateLead(w, r, org, strings.TrimPrefix(path, "/leads/"))
	case path == "/conversations" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.conversations(w, r, org)
	case path == "/escalations" && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.escalationQueue(w, r, org)
	case strings.HasPrefix(path, "/conversations/") && r.Method == "GET":
		if !s.requireAction(w, r, org, identity.ActionInboxRead) {
			return
		}
		s.conversation(w, r, org, strings.TrimPrefix(path, "/conversations/"))
	case strings.HasPrefix(path, "/conversations/") && r.Method == "PATCH":
		if !s.requireAction(w, r, org, identity.ActionInboxReply) {
			return
		}
		s.updateConversation(w, r, org, strings.TrimPrefix(path, "/conversations/"))
	case strings.HasPrefix(path, "/conversations/") && strings.HasSuffix(path, "/reply") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionInboxReply) {
			return
		}
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/conversations/"), "/reply")
		s.reply(w, r, org, id)
	case strings.HasPrefix(path, "/conversations/") && strings.HasSuffix(path, "/attachments") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionInboxReply) {
			return
		}
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/conversations/"), "/attachments")
		s.uploadAttachment(w, r, org, id)
	case strings.HasPrefix(path, "/conversations/") && strings.HasSuffix(path, "/escalate") && r.Method == "POST":
		if !s.requireAction(w, r, org, identity.ActionInboxReply) {
			return
		}
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/conversations/"), "/escalate")
		s.escalateConversation(w, r, org, id)
	default:
		writeError(w, 404, "not found")
	}
}

func (s *Server) requireAction(w http.ResponseWriter, r *http.Request, org string, action identity.Action) bool {
	if err := s.id.Authorize(r.Context(), principal(r), org, action); err != nil {
		writeError(w, http.StatusForbidden, "permission denied")
		return false
	}
	return true
}
