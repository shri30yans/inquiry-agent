// Command worker polls connected email accounts and ingests their new messages.
// WhatsApp is push driven and is handled by the API webhook process.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/assistant"
	"github.com/zyphrlabs/inquiry-agent/internal/inbox"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/email/imapsmtp"
	"github.com/zyphrlabs/inquiry-agent/internal/jobs"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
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
	whatsappIngestor, err := inbox.NewWhatsAppIngestor(database, clock.Real{})
	if err != nil {
		return fmt.Errorf("initialize WhatsApp provider-event replay: %w", err)
	}
	automations, err := workflows.NewRuntime(database)
	if err != nil {
		return fmt.Errorf("initialize automations: %w", err)
	}
	automaticReplies, err := inbox.NewAutomaticReplySender(database.Querier(), database, secretBox, emailDeps, log)
	if err != nil {
		return fmt.Errorf("initialize automatic replies: %w", err)
	}
	var bot *assistant.Service
	if cfg.LLM.APIKey != "" {
		repository, repoErr := assistant.NewPostgresRepository(database.Querier(), database)
		if repoErr != nil {
			return fmt.Errorf("initialize assistant repository: %w", repoErr)
		}
		generator, generatorErr := assistant.NewOpenAIModel(cfg.LLM)
		if generatorErr != nil {
			return fmt.Errorf("initialize reply generator: %w", generatorErr)
		}
		bot, err = assistant.New(repository, generator, cfg.LLM.MaxInputTokens, log)
		if err != nil {
			return fmt.Errorf("initialize reply assistant: %w", err)
		}
	}
	queue, err := jobs.New(database.Querier(), database, clock.Real{})
	if err != nil {
		return fmt.Errorf("initialize background job queue: %w", err)
	}
	workerName, err := os.Hostname()
	if err != nil || workerName == "" {
		workerName = "worker"
	}
	var workerWG sync.WaitGroup
	for i := 0; i < 4; i++ {
		workerWG.Add(1)
		go func(index int) {
			defer workerWG.Done()
			processQueuedJobs(ctx, fmt.Sprintf("%s-%d-%d", workerName, os.Getpid(), index), queue, database, syncer, whatsappIngestor, automations, bot, automaticReplies, log)
		}(i)
	}
	defer workerWG.Wait()
	interval := cfg.Mail.PollInterval
	if interval <= 0 {
		interval = 45 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	mailTicker := time.NewTicker(cfg.TransactionalEmail.PollInterval)
	defer mailTicker.Stop()
	log.Info("email sync worker started", "interval", interval)
	if err := enqueueScheduledWork(ctx, queue, database, interval, log); err != nil && !errors.Is(err, context.Canceled) {
		log.Error("background work scheduling failed", "error", secrets.Redact(err.Error()))
	}
	processTransactionalEmail(ctx, mailOutbox, log)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := enqueueScheduledWork(ctx, queue, database, interval, log); err != nil && !errors.Is(err, context.Canceled) {
				log.Error("background work scheduling failed", "error", secrets.Redact(err.Error()))
			}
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

const (
	jobEmailSync           = "email.sync_account"
	jobInboxProcessing     = "inbox.process_pending"
	jobEscalationSLA       = "escalation.notify_overdue"
	jobStalledSends        = "reply.expire_stalled"
	jobAttachmentSweep     = "attachment.expire_staged"
	jobProviderEventReplay = "provider_events.replay_whatsapp_statuses"
	jobLeaseDuration       = 5 * time.Minute
	jobMaxRuntime          = 30 * time.Minute
)

type emailSyncPayload struct {
	OrganizationID string `json:"organization_id"`
	AccountID      string `json:"account_id"`
}

func enqueueScheduledWork(ctx context.Context, queue *jobs.Queue, database *db.DB, interval time.Duration, log *observability.Logger) error {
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
	bucket := time.Now().UTC().Truncate(interval).UnixNano()
	for _, a := range accounts {
		if err := enqueue(ctx, queue, jobEmailSync, fmt.Sprintf("periodic:%s:%s:%d", jobEmailSync, a.id, bucket), emailSyncPayload{OrganizationID: a.org, AccountID: a.id}); err != nil {
			return err
		}
	}
	for _, jobType := range []string{jobInboxProcessing, jobEscalationSLA, jobStalledSends, jobAttachmentSweep, jobProviderEventReplay} {
		if err := enqueue(ctx, queue, jobType, fmt.Sprintf("periodic:%s:%d", jobType, bucket), struct{}{}); err != nil {
			return err
		}
	}
	if _, err := queue.PruneCompleted(ctx, time.Now().UTC().Add(-14*24*time.Hour)); err != nil {
		log.Warn("completed background job retention cleanup failed", "error", secrets.Redact(err.Error()))
	}
	return nil
}

func enqueue(ctx context.Context, queue *jobs.Queue, jobType, key string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = queue.Enqueue(ctx, jobs.Input{Type: jobType, Payload: raw, IdempotencyKey: key})
	return err
}

func processQueuedJobs(ctx context.Context, workerID string, queue *jobs.Queue, database *db.DB, syncer *inbox.EmailSyncer, whatsappIngestor *inbox.WhatsAppIngestor, automations *workflows.Runtime, bot *assistant.Service, automaticReplies *inbox.AutomaticReplySender, log *observability.Logger) {
	for ctx.Err() == nil {
		claimed, err := queue.Claim(ctx, workerID, 1, jobLeaseDuration)
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				log.Error("background job claim failed", "worker", workerID, "error", secrets.Redact(err.Error()))
			}
			if !pause(ctx, time.Second) {
				return
			}
			continue
		}
		if len(claimed) == 0 {
			if !pause(ctx, time.Second) {
				return
			}
			continue
		}
		job := claimed[0]
		jobErr, leaseErr := processJobWithLease(ctx, queue, job, func(jobCtx context.Context) error {
			return processJob(jobCtx, job, database, syncer, whatsappIngestor, automations, bot, automaticReplies, log)
		})
		if errors.Is(leaseErr, jobs.ErrLeaseLost) {
			log.Warn("background job lease expired during processing", "job_id", job.ID, "job_type", job.Type)
			continue
		}
		if leaseErr != nil {
			jobErr = errors.Join(jobErr, fmt.Errorf("renew background job lease: %w", leaseErr))
		}
		if jobErr != nil {
			if failErr := queue.Fail(ctx, job, jobErr); failErr != nil && !errors.Is(failErr, jobs.ErrLeaseLost) {
				log.Error("background job failure could not be recorded", "job_id", job.ID, "error", secrets.Redact(failErr.Error()))
			}
			log.Error("background job failed", "job_id", job.ID, "job_type", job.Type, "attempt", job.Attempts, "error", secrets.Redact(jobErr.Error()))
			continue
		}
		if err := queue.Complete(ctx, job.ID, job.LeaseToken); err != nil && !errors.Is(err, jobs.ErrLeaseLost) {
			log.Error("background job completion could not be recorded", "job_id", job.ID, "job_type", job.Type, "error", secrets.Redact(err.Error()))
		}
	}
}

func processJobWithLease(ctx context.Context, queue *jobs.Queue, job jobs.Job, work func(context.Context) error) (error, error) {
	workCtx, cancel := context.WithTimeout(ctx, jobMaxRuntime)
	defer cancel()
	leaseDone := make(chan error, 1)
	go func() {
		leaseDone <- maintainJobLease(workCtx, cancel, queue, job)
	}()
	workErr := work(workCtx)
	cancel()
	leaseErr := <-leaseDone
	return workErr, leaseErr
}

func maintainJobLease(ctx context.Context, cancel context.CancelFunc, queue *jobs.Queue, job jobs.Job) error {
	ticker := time.NewTicker(jobLeaseDuration / 3)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if ctx.Err() != nil {
				return nil
			}
			renewCtx, stop := context.WithTimeout(ctx, 10*time.Second)
			err := queue.Extend(renewCtx, job, jobLeaseDuration)
			stop()
			if err != nil {
				cancel()
				return err
			}
		}
	}
}

func processJob(ctx context.Context, job jobs.Job, database *db.DB, syncer *inbox.EmailSyncer, whatsappIngestor *inbox.WhatsAppIngestor, automations *workflows.Runtime, bot *assistant.Service, automaticReplies *inbox.AutomaticReplySender, log *observability.Logger) error {
	switch job.Type {
	case jobEmailSync:
		var payload emailSyncPayload
		if err := json.Unmarshal(job.Payload, &payload); err != nil || ids.Validate(payload.OrganizationID) != nil || ids.Validate(payload.AccountID) != nil {
			return errors.New("invalid email sync job payload")
		}
		syncCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		result, err := syncer.SyncAccount(syncCtx, payload.OrganizationID, payload.AccountID)
		if errors.Is(err, inbox.ErrSyncInProgress) || errors.Is(err, inbox.ErrAccountNotSyncable) {
			return nil
		}
		if err != nil {
			return err
		}
		if result.Created > 0 {
			log.Info("email messages ingested", "account_id", payload.AccountID, "count", result.Created)
		}
		return nil
	case jobInboxProcessing:
		count, err := automations.RunPending(ctx, 50)
		if count > 0 {
			log.Info("automation events processed", "count", count)
		}
		if err != nil {
			return err
		}
		// A single job owns this ordering so another queue worker cannot draft
		// before the current automation batch has assigned or escalated messages.
		if bot != nil {
			count, err = bot.GeneratePending(ctx, 5)
			if count > 0 {
				log.Info("assistant drafts created", "count", count)
			}
			if err != nil {
				return err
			}
		}
		if automaticReplies == nil {
			return nil
		}
		sent, err := automaticReplies.SendPending(ctx, 5)
		if sent > 0 {
			log.Info("automatic assistant replies attempted", "count", sent)
		}
		return err
	case jobEscalationSLA:
		count, err := inbox.NotifyOverdueEscalations(ctx, database)
		if count > 0 {
			log.Info("escalation SLA notifications created", "count", count)
		}
		return err
	case jobStalledSends:
		count, err := inbox.ExpireStalledSends(ctx, database)
		if count > 0 {
			log.Warn("replies with unfinished sends need reconciliation", "count", count)
		}
		return err
	case jobAttachmentSweep:
		count, err := syncer.ExpireStagedAttachments(ctx, 100)
		if count > 0 {
			log.Info("expired staged attachments removed", "count", count)
		}
		return err
	case jobProviderEventReplay:
		count, err := whatsappIngestor.ReplayPendingStatuses(ctx, 100)
		if count > 0 {
			log.Info("WhatsApp provider status events replayed", "count", count)
		}
		return err
	default:
		return fmt.Errorf("unhandled background job type %q", job.Type)
	}
}

func pause(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
