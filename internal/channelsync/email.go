package channelsync

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

// EmailSyncer turns provider messages into the shared inbox model. Both the API's
// manual sync route and the scheduled worker use this same application service.
type EmailSyncer struct {
	database *db.DB
	repo     repository
	secrets  *secrets.Registry
	deps     email.Deps
	files    blobstore.Store
	ingest   Ingest
}

func NewEmailSyncer(database *db.DB, secretBox *secrets.Registry, deps email.Deps, files blobstore.Store, ingest Ingest) (*EmailSyncer, error) {
	if database == nil || ingest == nil {
		return nil, errors.New("channelsync: email sync needs a database")
	}
	return &EmailSyncer{database: database, repo: repository{database: database}, secrets: secretBox, deps: deps, files: files, ingest: ingest}, nil
}

// ErrSyncInProgress reports that another process is already syncing the
// account. The caller should not retry immediately; the running sync will
// pick up the same mail.
var ErrSyncInProgress = errors.New("channelsync: a sync for this mailbox is already running")

// ErrAccountNotSyncable reports a mailbox that is missing or not active.
var ErrAccountNotSyncable = errors.New("channelsync: mailbox is not connected for receiving")

// SyncAccount fetches new mail for one mailbox. Only one sync per account runs
// at a time across all processes, so the stored cursor only moves forward.
// Each outcome is recorded in provider_sync_state.
func (s *EmailSyncer) SyncAccount(ctx context.Context, orgID, accountID string) (email.SyncResult, error) {
	if s.secrets == nil {
		return email.SyncResult{}, errors.New("inbox: APP_ENCRYPTION_KEY is required for email sync")
	}
	unlock, err := s.lockAccount(ctx, accountID)
	if err != nil {
		return email.SyncResult{}, err
	}
	defer unlock()

	plan, err := s.planSync(ctx, orgID, accountID)
	if err != nil {
		return email.SyncResult{}, err
	}
	result, err := plan.run(ctx, func(ctx context.Context, message email.InboundMessage) error {
		return s.storeInbound(ctx, orgID, accountID, message)
	})
	if err != nil {
		if recordErr := s.recordSyncFailure(ctx, orgID, accountID, plan.scope, err); recordErr != nil {
			return email.SyncResult{}, errors.Join(err, recordErr)
		}
		return email.SyncResult{}, err
	}
	err = s.repo.recordSyncSuccess(ctx, orgID, accountID, plan.scope, result.NewCursor.Value)
	if err != nil {
		return email.SyncResult{}, err
	}
	return result, nil
}

// lockAccount takes a session-level advisory lock for the account on a
// dedicated connection and returns the function that releases it.
func (s *EmailSyncer) lockAccount(ctx context.Context, accountID string) (func(), error) {
	return s.repo.lockAccount(ctx, accountID)
}

// syncPlan is everything needed to fetch one mailbox: the adapter, the
// account, its scope and where the last successful sync stopped.
type syncPlan struct {
	syncer      email.Synchronizer
	account     email.Account
	credentials email.Credentials
	scope       string
	cursor      *email.SyncCursor
}

func (p syncPlan) run(ctx context.Context, sink func(context.Context, email.InboundMessage) error) (email.SyncResult, error) {
	if p.cursor == nil {
		return p.syncer.InitialSync(ctx, p.account, p.credentials, 100, sink)
	}
	return p.syncer.SyncSince(ctx, p.account, p.credentials, *p.cursor, 100, sink)
}

func (s *EmailSyncer) planSync(ctx context.Context, orgID, accountID string) (syncPlan, error) {
	account, err := s.repo.emailAccount(ctx, orgID, accountID)
	if err != nil {
		return syncPlan{}, err
	}
	credentials, err := s.loadCredentials(ctx, accountID)
	if err != nil {
		return syncPlan{}, err
	}
	adapter, err := email.ForProviderWithDeps(account.Provider, s.deps)
	if err != nil {
		return syncPlan{}, err
	}
	syncer, ok := adapter.(email.Synchronizer)
	if !ok {
		return syncPlan{}, errors.New("email provider does not support sync")
	}
	scopeResolver, ok := adapter.(email.SyncScopeResolver)
	if !ok {
		return syncPlan{}, errors.New("email provider does not expose sync scopes")
	}
	scope, err := scopeResolver.SyncScope(ctx, account)
	if err != nil {
		return syncPlan{}, err
	}
	plan := syncPlan{syncer: syncer, account: account, credentials: credentials, scope: scope}
	var cursor email.SyncCursor
	value, found, err := s.repo.syncCursor(ctx, accountID, scope)
	if err != nil {
		return syncPlan{}, err
	}
	if found {
		cursor.Value = value
		plan.cursor = &cursor
	}
	return plan, nil
}

// recordSyncFailure counts consecutive failures without moving the cursor.
// The detail is redacted because adapter errors can echo server responses.
func (s *EmailSyncer) recordSyncFailure(ctx context.Context, orgID, accountID, scope string, cause error) error {
	detail := secrets.Redact(cause.Error())
	if len(detail) > 500 {
		detail = detail[:500]
	}
	return s.repo.recordSyncFailure(context.WithoutCancel(ctx), orgID, accountID, scope, detail)
}

func (s *EmailSyncer) loadCredentials(ctx context.Context, accountID string) (email.Credentials, error) {
	rows, err := s.repo.credentials(ctx, accountID)
	if err != nil {
		return email.Credentials{}, err
	}
	creds := email.Credentials{Values: make(map[string]string)}
	for _, row := range rows {
		plain, e := s.secrets.Open(row.ciphertext)
		if e != nil {
			return email.Credentials{}, e
		}
		creds.Values[row.key] = plain
	}
	return creds, nil
}

func (s *EmailSyncer) storeInbound(ctx context.Context, orgID, accountID string, message email.InboundMessage) error {
	for i := range message.Attachments {
		if message.Attachments[i].Content != nil {
			defer message.Attachments[i].Content.Close()
		}
	}
	arrival := message.ReceivedAt
	if arrival.IsZero() {
		arrival = message.Date
	}
	date := message.Date
	if date.IsZero() {
		date = clock.Real{}.Now().UTC()
	}
	var storedKeys []string
	err := s.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		to := make([]string, 0, len(message.To))
		for _, recipient := range message.To {
			to = append(to, recipient.Address)
		}
		cc := make([]string, 0, len(message.Cc))
		for _, recipient := range message.Cc {
			cc = append(cc, recipient.Address)
		}
		headers, _ := json.Marshal(message.Headers)
		attachments := make([]conversations.InboundAttachment, 0, len(message.Attachments))
		for _, a := range message.Attachments {
			attachments = append(attachments, conversations.InboundAttachment{Filename: a.Filename, ContentType: a.ContentType, Size: a.Size, Content: a.Content, Inline: a.Inline})
		}
		var contact *conversations.ContactIdentifier
		if parsed, err := mail.ParseAddress(strings.TrimSpace(message.From.Address)); err == nil && parsed.Address != "" {
			contact = &conversations.ContactIdentifier{Kind: "email", Value: strings.ToLower(parsed.Address), Raw: message.From.Address, Channel: "email", DisplayName: strings.TrimSpace(message.From.DisplayName)}
		}
		result, err := s.ingest.Ingest(ctx, tx, conversations.IngestInput{
			OrganizationID: orgID, AccountID: accountID, Channel: "email", ProviderMessageID: message.ProviderMessageID,
			ProviderThreadID: message.ProviderThreadID, InternetMessageID: message.InternetMessageID, InReplyTo: message.InReplyTo,
			References: message.References, Contact: contact, FromAddress: message.From.Address, FromName: message.From.DisplayName,
			To: to, Cc: cc, Subject: message.Subject, Body: message.TextBody, HTMLBody: message.HTMLBody,
			Headers: headers, BodyTruncated: message.BodyTruncated, TruncatedAt: message.TruncatedAt,
			ReceivedAt: arrival, SentAt: date, Attachments: attachments,
		})
		storedKeys = result.StoredAttachmentKeys
		if err != nil {
			return err
		}
		if result.Duplicate {
			return email.ErrDuplicate
		}
		return nil
	})
	if err != nil {
		cleanupCtx := context.WithoutCancel(ctx)
		for _, key := range storedKeys {
			if cleanupErr := s.files.Delete(cleanupCtx, key); cleanupErr != nil && s.deps.Log != nil {
				s.deps.Log.ErrorContext(cleanupCtx, "failed to clean up unreferenced email attachment", "org_id", orgID, "error", cleanupErr)
			}
		}
	}
	return err
}
