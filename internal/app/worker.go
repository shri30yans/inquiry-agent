package app

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/channelsync"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/jobs"
	"github.com/zyphrlabs/inquiry-agent/internal/outbound"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/presence"
	"github.com/zyphrlabs/inquiry-agent/internal/transactionalemail"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
	"github.com/zyphrlabs/inquiry-agent/internal/workflows"
)

type Worker struct {
	Database         *db.DB
	Logger           *observability.Logger
	Queue            *jobs.Queue
	EmailSync        *channelsync.EmailSyncer
	Attachments      *delivery.AttachmentService
	WhatsAppDelivery *delivery.WhatsAppStatusService
	Automations      *workflows.Runtime
	Agent            *agents.Service
	AutomaticReplies *delivery.AutomaticReplySender
	MailOutbox       *transactionalemail.Outbox
	Outbound         *outbound.Repository
}

func NewWorker(ctx context.Context, cfg config.Config, deps Dependencies) (Worker, error) {
	database, logger := deps.Database, deps.Logger
	if database == nil {
		return Worker{}, fmt.Errorf("app: worker database is required")
	}
	key, err := cfg.RequireEncryptionKey()
	if err != nil {
		return Worker{}, err
	}
	secretBox, err := secrets.NewRegistry(key)
	if err != nil {
		return Worker{}, err
	}
	sender, err := workerTransactionalSender(ctx, cfg.TransactionalEmail, logger)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize transactional email provider: %w", err)
	}
	mailOutbox, err := transactionalemail.NewOutbox(database.Querier(), secretBox, sender, clock.Real{}, cfg.TransactionalEmail.MaxAttempts, 3*time.Minute, time.Minute)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize transactional email outbox: %w", err)
	}
	websiteEmail, err := transactionalemail.NewQueue(database.Querier(), secretBox)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize website email queue: %w", err)
	}
	outboundRepo, err := outbound.NewRepository(database.Querier(), database, secretBox)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize outbound delivery: %w", err)
	}
	emailDeps := email.Deps{Limits: email.LimitsFromMail(cfg.Mail), Clock: clock.Real{}, Log: logger}
	files, err := blobstore.NewLocal(cfg.Files.Root)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize attachment storage: %w", err)
	}
	attachments, err := delivery.NewAttachmentService(database.Querier(), database, files, logger)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize attachment delivery service: %w", err)
	}
	ingest := conversations.NewIngest(files, emailDeps.Limits.WithDefaults().MaxAttachmentBytes, logger)
	contactRepo, err := contacts.NewPostgresRepository(database.Querier(), database)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize contacts for website visitors: %w", err)
	}
	contactService, err := contacts.NewService(contactRepo)
	if err != nil {
		return Worker{}, err
	}
	presenceRepo, err := presence.NewPostgresRepository(database.Querier())
	if err != nil {
		return Worker{}, fmt.Errorf("initialize teammate presence: %w", err)
	}
	presenceService, err := presence.NewService(presenceRepo)
	if err != nil {
		return Worker{}, err
	}
	captureRule, err := handling.NewContactCaptureRule(presenceService)
	if err != nil {
		return Worker{}, err
	}
	websiteService, err := website.NewService(database.Querier(), database, clock.Real{}, ingest, contactService, captureRule, cfg.Mode == config.ModeDevelopment)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize website contact capture: %w", err)
	}
	websiteService.SetConversationEmail(websiteEmail)
	syncer, err := channelsync.NewEmailSyncer(database, secretBox, emailDeps, files, ingest)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize channel sync: %w", err)
	}
	whatsapp, err := delivery.NewWhatsAppStatusService(database, clock.Real{})
	if err != nil {
		return Worker{}, fmt.Errorf("initialize WhatsApp delivery status service: %w", err)
	}
	automations, err := workflows.NewRuntime(database)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize automations: %w", err)
	}
	replies, err := delivery.NewAutomaticReplySender(database.Querier(), database, handling.NewPostgresAutomaticReplyPolicy(), outboundRepo, secretBox, emailDeps, logger)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize automatic replies: %w", err)
	}
	replies.SetWebsiteReplyPublisher(websiteService)
	var bot *agents.Service
	model, err := NewModel(ctx, cfg.LLM)
	if err != nil {
		return Worker{}, fmt.Errorf("initialize reply model: %w", err)
	}
	if model != nil {
		repository, err := agents.NewPostgresRepository(database.Querier(), database)
		if err != nil {
			return Worker{}, fmt.Errorf("initialize agent repository: %w", err)
		}
		tools, knowledgeSearch, err := NewAgentToolDependencies(database, repository, websiteService, outboundRepo)
		if err != nil {
			return Worker{}, fmt.Errorf("initialize agent tool dependencies: %w", err)
		}
		verifier, err := NewClaimVerifier(ctx, cfg.LLM, model)
		if err != nil {
			return Worker{}, fmt.Errorf("initialize claim verifier: %w", err)
		}
		bot, err = agents.New(repository, model, verifier, cfg.LLM.MaxInputTokens, AgentLoopConfig(cfg.LLM), logger, func(ctx context.Context, org, conversation, question string) error {
			return knowledgeSearch.RecordUnanswered(ctx, org, conversation, question)
		}, tools...)
		if err != nil {
			return Worker{}, fmt.Errorf("initialize reply agents: %w", err)
		}
	}
	queue, err := jobs.New(database.Querier(), database, clock.Real{})
	if err != nil {
		return Worker{}, fmt.Errorf("initialize background job queue: %w", err)
	}
	return Worker{Database: database, Logger: logger, Queue: queue, EmailSync: syncer, Attachments: attachments,
		WhatsAppDelivery: whatsapp, Automations: automations, Agent: bot, AutomaticReplies: replies, MailOutbox: mailOutbox, Outbound: outboundRepo}, nil
}

func workerTransactionalSender(ctx context.Context, cfg config.TransactionalEmail, logger *observability.Logger) (transactionalemail.Sender, error) {
	switch cfg.Provider {
	case "console":
		return transactionalemail.NewConsoleSender(os.Stdout, logger.Logger), nil
	case "ses":
		return transactionalemail.NewSESSender(ctx, cfg.SESRegion, cfg.From)
	case "smtp":
		return transactionalemail.NewSMTPSender(transactionalemail.SMTPConfig{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.From, TLSMode: cfg.SMTPTLSMode, Timeout: 30 * time.Second})
	default:
		return nil, fmt.Errorf("unsupported transactional email provider %q", cfg.Provider)
	}
}
