// Command worker polls connected email accounts and ingests their new messages.
// WhatsApp is push driven and is handled by the API webhook process.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/assistant"
	"github.com/zyphrlabs/inquiry-agent/internal/inbox"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/email/imapsmtp"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/transactionalemail"
	"github.com/zyphrlabs/inquiry-agent/internal/workflows"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "worker: %s\n", secrets.Redact(err.Error()))
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := observability.NewLogger(observability.Options{Level: cfg.LogLevel, JSON: cfg.Mode != config.ModeDevelopment})
	database, err := db.Open(ctx, cfg.DB, "inquiry-agent-worker")
	if err != nil {
		return err
	}
	defer database.Close()
	key, err := cfg.RequireEncryptionKey()
	if err != nil {
		return err
	}
	secretBox, err := secrets.NewRegistry(key)
	if err != nil {
		return err
	}
	transactionalSender, err := newTransactionalSender(ctx, cfg.TransactionalEmail, log)
	if err != nil {
		return fmt.Errorf("initialize transactional email provider: %w", err)
	}
	mailOutbox, err := transactionalemail.NewOutbox(database.Querier(), secretBox, transactionalSender, clock.Real{},
		cfg.TransactionalEmail.MaxAttempts, 3*time.Minute, time.Minute)
	if err != nil {
		return fmt.Errorf("initialize transactional email outbox: %w", err)
	}
	emailDeps := email.Deps{
		Limits: email.LimitsFromMail(cfg.Mail),
		Clock:  clock.Real{}, Log: log,
	}
	files, err := blobstore.NewLocal(cfg.Files.Root)
	if err != nil {
		return fmt.Errorf("initialize attachment storage: %w", err)
	}
	syncer, err := inbox.NewEmailSyncer(database, secretBox, emailDeps, files)
	if err != nil {
		return fmt.Errorf("initialize channel sync: %w", err)
	}
	automations, err := workflows.NewRuntime(database)
	if err != nil {
		return fmt.Errorf("initialize automations: %w", err)
	}
	var bot *assistant.Service
	if cfg.LLM.APIKey != "" {
		bot, err = assistant.New(database, cfg.LLM, log)
		if err != nil {
			return fmt.Errorf("initialize reply assistant: %w", err)
		}
	}
	interval := cfg.Mail.PollInterval
	if interval <= 0 {
		interval = 45 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	mailTicker := time.NewTicker(cfg.TransactionalEmail.PollInterval)
	defer mailTicker.Stop()
	log.Info("email sync worker started", "interval", interval)
	processTransactionalEmail(ctx, mailOutbox, log)
	for {
		if err := syncMailboxes(ctx, database, syncer, log); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("email mailbox sweep failed", "error", secrets.Redact(err.Error()))
		}
		// Automations run before drafting so a conversation they escalate or
		// assign to a person is not drafted for in the same tick.
		runs, err := automations.RunPending(ctx, 50)
		if runs > 0 {
			log.Info("automation events processed", "count", runs)
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Error("automation sweep had failures", "error", secrets.Redact(err.Error()))
		}
		if bot != nil {
			count, err := bot.GeneratePending(ctx, 5)
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Error("assistant draft sweep failed", "error", secrets.Redact(err.Error()))
			} else if count > 0 {
				log.Info("assistant drafts created", "count", count)
			}
		}
		created, err := inbox.NotifyOverdueEscalations(ctx, database)
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Error("escalation SLA sweep failed", "error", secrets.Redact(err.Error()))
		} else if created > 0 {
			log.Info("escalation SLA notifications created", "count", created)
		}
		stalled, err := inbox.ExpireStalledSends(ctx, database)
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Error("stalled send sweep failed", "error", secrets.Redact(err.Error()))
		} else if stalled > 0 {
			log.Warn("replies with unfinished sends need reconciliation", "count", stalled)
		}
		cleaned, err := syncer.ExpireStagedAttachments(ctx, 100)
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Error("staged attachment cleanup failed", "error", secrets.Redact(err.Error()))
		} else if cleaned > 0 {
			log.Info("expired staged attachments removed", "count", cleaned)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case <-mailTicker.C:
			processTransactionalEmail(ctx, mailOutbox, log)
		}
	}
}

func processTransactionalEmail(ctx context.Context, outbox *transactionalemail.Outbox, log *observability.Logger) {
	count, err := outbox.Process(ctx, 20)
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Error("transactional email outbox sweep failed", "error", secrets.Redact(err.Error()))
	} else if count > 0 {
		log.Info("transactional emails processed", "count", count)
	}
}

func newTransactionalSender(ctx context.Context, cfg config.TransactionalEmail, log *observability.Logger) (transactionalemail.Sender, error) {
	switch cfg.Provider {
	case "console":
		return transactionalemail.NewConsoleSender(os.Stdout, log.Logger), nil
	case "ses":
		return transactionalemail.NewSESSender(ctx, cfg.SESRegion, cfg.From)
	case "smtp":
		return transactionalemail.NewSMTPSender(transactionalemail.SMTPConfig{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
			From: cfg.From, TLSMode: cfg.SMTPTLSMode, Timeout: 30 * time.Second,
		})
	default:
		return nil, fmt.Errorf("unsupported transactional email provider %q", cfg.Provider)
	}
}

func syncMailboxes(ctx context.Context, database *db.DB, syncer *inbox.EmailSyncer, log *observability.Logger) error {
	rows, err := database.Pool().Query(ctx, `SELECT id::text,org_id::text FROM channel_accounts WHERE channel='email' AND status='active' ORDER BY created_at`)
	if err != nil {
		return err
	}
	type account struct{ id, org string }
	accounts := []account{}
	for rows.Next() {
		var a account
		if err := rows.Scan(&a.id, &a.org); err != nil {
			rows.Close()
			return err
		}
		accounts = append(accounts, a)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, a := range accounts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		syncCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		result, err := syncer.SyncAccount(syncCtx, a.org, a.id)
		cancel()
		if errors.Is(err, inbox.ErrSyncInProgress) {
			continue
		}
		if err != nil {
			log.Warn("email account sync failed", "account_id", a.id, "error", secrets.Redact(err.Error()))
			continue
		}
		if result.Created > 0 {
			log.Info("email messages ingested", "account_id", a.id, "count", result.Created)
		}
	}
	return nil
}
