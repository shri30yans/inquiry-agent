package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/zyphrlabs/inquiry-agent/internal/accounts"
	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/analytics"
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
	"github.com/zyphrlabs/inquiry-agent/internal/outbound"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/presence"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"github.com/zyphrlabs/inquiry-agent/internal/templates"
	"github.com/zyphrlabs/inquiry-agent/internal/transactionalemail"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
	"github.com/zyphrlabs/inquiry-agent/internal/workflowbuilder"
	"github.com/zyphrlabs/inquiry-agent/internal/workflows"
)

type Dependencies struct {
	Database *db.DB
	Logger   *observability.Logger
	Model    runtime.Model
}

type API struct {
	AgentTester         *agents.Service
	AgentManager        *agents.AgentManager
	HandlingRepo        *handling.PolicyRepository
	HandlingEscalations *handling.EscalationRepository
	Website             *website.WebsiteService
	Notes               *conversations.NoteService
	ConversationInbox   *conversations.Inbox
	Identity            *identity.Service
	Accounts            *accounts.Service
	Invites             *invites.Service
	Presence            *presence.Service
	ContactService      *contacts.Service
	Analytics           *analytics.Service
	LeadService         *leads.Service
	ChannelRepo         *channels.PostgresRepository
	KnowledgeRepo       *knowledge.PostgresRepository
	WorkflowRepo        *workflows.PostgresManagementRepository
	NotificationRepo    *notifications.PostgresNotificationRepository
	Outbound            OutboundService
	OutboundEvents      outbound.EventWriter
	SavedViewRepo       *conversations.PostgresRepository
	Verifier            identity.TokenVerifier
	Config              config.Config
	Box                 *secrets.Registry
	Files               blobstore.Store
	Attachments         *delivery.AttachmentService
	EmailSync           *channelsync.EmailSyncer
	Replies             *delivery.ReplyCoordinator
	EmailDeps           email.Deps
	WorkflowBuilder     *workflowbuilder.Generator
	TemplateService     *templates.Service
	Health              *health.Service
	WorkflowRuntime     *workflows.Runtime
	Logger              *observability.Logger
}

type OutboundService interface {
	Configure(context.Context, string, string) (string, error)
	List(context.Context, string, int, int) ([]outbound.Delivery, error)
	Replay(context.Context, string, string) error
}

var ErrInvalidOutbound = outbound.ErrInvalid

func NewAPI(cfg config.Config, deps Dependencies) (API, error) {
	database, logger := deps.Database, deps.Logger
	if database == nil {
		return API{}, errors.New("app: API database is required")
	}
	q, tx := database.Querier(), accounts.TransactionRunner(database)
	var box *secrets.Registry
	key, keyErr := cfg.RequireEncryptionKey()
	if keyErr == nil {
		box, keyErr = secrets.NewRegistry(key)
	}
	if keyErr != nil && cfg.Mode != config.ModeDevelopment {
		return API{}, keyErr
	}
	accountRepository := accounts.NewRepository(tx)
	accountService, err := accounts.NewService(accountRepository, q, tx, clock.Real{}, logger)
	if err != nil {
		return API{}, err
	}
	identityService, err := identity.NewService(accountService)
	if err != nil {
		return API{}, err
	}
	inviteService, err := invites.NewService(&invites.Repository{}, inviteAccountAccess{repository: accountRepository}, accountService, q, tx, clock.Real{})
	if err != nil {
		return API{}, err
	}
	mailDeps := email.Deps{Limits: email.LimitsFromMail(cfg.Mail), Clock: clock.Real{}, Log: logger}
	files, err := blobstore.NewLocal(cfg.Files.Root)
	if err != nil {
		return API{}, err
	}
	attachments, err := delivery.NewAttachmentService(q, tx, files, logger)
	if err != nil {
		return API{}, err
	}
	ingest := conversations.NewIngest(files, mailDeps.Limits.WithDefaults().MaxAttachmentBytes, logger)
	workflowRuntime, err := workflows.NewRuntime(database)
	if err != nil {
		return API{}, err
	}
	workflowRepo, err := workflows.NewPostgresManagementRepository(q, tx)
	if err != nil {
		return API{}, err
	}
	templateService, err := NewTemplates(q)
	if err != nil {
		return API{}, err
	}
	healthService, err := NewHealth(q)
	if err != nil {
		return API{}, err
	}
	emailSync, err := channelsync.NewEmailSyncer(database, box, mailDeps, files, ingest)
	if err != nil {
		return API{}, err
	}
	outboundRepo, err := outbound.NewRepository(q, tx, box)
	if err != nil {
		return API{}, err
	}
	replies, err := delivery.NewReplyCoordinator(q, tx)
	if err != nil {
		return API{}, err
	}
	contactRepo, err := contacts.NewPostgresRepository(q, tx)
	if err != nil {
		return API{}, err
	}
	contactService, err := contacts.NewService(contactRepo)
	if err != nil {
		return API{}, err
	}
	presenceRepo, err := presence.NewPostgresRepository(q)
	if err != nil {
		return API{}, err
	}
	presenceService, err := presence.NewService(presenceRepo)
	if err != nil {
		return API{}, err
	}
	analyticsRepo, err := analytics.NewPostgresRepository(q)
	if err != nil {
		return API{}, err
	}
	analyticsService, err := analytics.NewService(analyticsRepo)
	if err != nil {
		return API{}, err
	}
	leadRepo, err := leads.NewPostgresRepository(q, tx, outboundRepo)
	if err != nil {
		return API{}, err
	}
	leadService, err := leads.NewService(leadRepo)
	if err != nil {
		return API{}, err
	}
	channelRepo, err := channels.NewPostgresRepository(q, tx)
	if err != nil {
		return API{}, err
	}
	knowledgeRepo, err := knowledge.NewPostgresRepository(q, tx)
	if err != nil {
		return API{}, err
	}
	notificationRepo, err := notifications.NewPostgresNotificationRepository(q)
	if err != nil {
		return API{}, err
	}
	savedViewRepo, err := conversations.NewPostgresRepository(q)
	if err != nil {
		return API{}, err
	}
	conversationRepo, err := conversations.NewPostgresInboxRepository(q, database)
	if err != nil {
		return API{}, err
	}
	conversationInbox, err := conversations.NewInbox(conversationRepo)
	if err != nil {
		return API{}, err
	}
	captureRule, err := handling.NewContactCaptureRule(presenceService)
	if err != nil {
		return API{}, err
	}
	websiteService, err := website.NewService(q, tx, clock.Real{}, ingest, contactService, captureRule, cfg.Mode == config.ModeDevelopment)
	if err != nil {
		return API{}, err
	}
	if box != nil {
		websiteEmail, err := transactionalemail.NewQueue(q, box)
		if err != nil {
			return API{}, err
		}
		websiteService.SetConversationEmail(websiteEmail)
		replies.SetWebsiteReplyPublisher(websiteService)
	}
	notes, err := conversations.NewNoteService(q, tx)
	if err != nil {
		return API{}, err
	}
	agentRepo, err := agents.NewPostgresRepository(q, database)
	if err != nil {
		return API{}, err
	}
	agentManager, err := agents.NewAgentManager(agentRepo)
	if err != nil {
		return API{}, err
	}
	handlingRepo, err := handling.NewPolicyRepository(q, tx)
	if err != nil {
		return API{}, err
	}
	escalationRepo, err := handling.NewEscalationRepository(q, tx, outboundRepo)
	if err != nil {
		return API{}, err
	}
	model := deps.Model
	if model == nil {
		model, err = NewModel(context.Background(), cfg.LLM)
		if err != nil {
			return API{}, fmt.Errorf("initialize model: %w", err)
		}
	}
	var workflowGenerator *workflowbuilder.Generator
	if model != nil {
		workflowGenerator, err = NewWorkflowGenerator(q, model)
		if err != nil {
			return API{}, err
		}
	}
	var agentService *agents.Service
	if model != nil {
		tools, knowledgeSearch, err := NewAgentToolDependencies(database, agentRepo, websiteService, outboundRepo)
		if err != nil {
			return API{}, err
		}
		verifier, err := NewClaimVerifier(context.Background(), cfg.LLM, model)
		if err != nil {
			return API{}, err
		}
		agentService, err = agents.New(agentRepo, model, verifier, cfg.LLM.MaxInputTokens, AgentLoopConfig(cfg.LLM), logger, func(ctx context.Context, org, conversation, question string) error {
			return knowledgeSearch.RecordUnanswered(ctx, org, conversation, question)
		}, tools...)
		if err != nil {
			return API{}, err
		}
	}
	verifier, err := identity.NewSupabaseTokenVerifier(cfg.Auth)
	if err != nil {
		return API{}, err
	}
	return API{AgentTester: agentService, AgentManager: agentManager, HandlingRepo: handlingRepo, HandlingEscalations: escalationRepo,
		Website: websiteService, Notes: notes, ConversationInbox: conversationInbox, Identity: identityService, Accounts: accountService, Invites: inviteService, Presence: presenceService, ContactService: contactService,
		Analytics: analyticsService, LeadService: leadService, ChannelRepo: channelRepo, KnowledgeRepo: knowledgeRepo, WorkflowRepo: workflowRepo,
		NotificationRepo: notificationRepo, Outbound: outboundRepo, OutboundEvents: outboundRepo, SavedViewRepo: savedViewRepo, Verifier: verifier, Config: cfg, Box: box, Files: files,
		Attachments: attachments, EmailSync: emailSync, Replies: replies, EmailDeps: mailDeps, WorkflowBuilder: workflowGenerator,
		TemplateService: templateService, Health: healthService, WorkflowRuntime: workflowRuntime, Logger: logger}, nil
}
