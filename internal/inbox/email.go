package inbox

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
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
	secrets  *secrets.Registry
	deps     email.Deps
	files    blobstore.Store
}

func NewEmailSyncer(database *db.DB, secretBox *secrets.Registry, deps email.Deps, files blobstore.Store) (*EmailSyncer, error) {
	if database == nil {
		return nil, errors.New("inbox: email sync needs a database")
	}
	return &EmailSyncer{database: database, secrets: secretBox, deps: deps, files: files}, nil
}

// ErrSyncInProgress reports that another process is already syncing the
// account. The caller should not retry immediately; the running sync will
// pick up the same mail.
var ErrSyncInProgress = errors.New("inbox: a sync for this mailbox is already running")

// ErrAccountNotSyncable reports a mailbox that is missing or not active.
var ErrAccountNotSyncable = errors.New("inbox: mailbox is not connected for receiving")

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
	_, err = s.database.Querier().Exec(ctx, `INSERT INTO provider_sync_state(account_id,org_id,sync_scope,cursor_value,last_attempt_at,last_success_at,status,consecutive_failures) VALUES($1::uuid,$2::uuid,$3,$4,now(),now(),'healthy',0) ON CONFLICT(account_id,sync_scope) DO UPDATE SET cursor_value=excluded.cursor_value,last_attempt_at=now(),last_success_at=now(),status='healthy',consecutive_failures=0,detail=NULL`, accountID, orgID, plan.scope, result.NewCursor.Value)
	if err != nil {
		return email.SyncResult{}, err
	}
	return result, nil
}

// lockAccount takes a session-level advisory lock for the account on a
// dedicated connection and returns the function that releases it.
func (s *EmailSyncer) lockAccount(ctx context.Context, accountID string) (func(), error) {
	conn, err := s.database.Pool().Acquire(ctx)
	if err != nil {
		return nil, err
	}
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('email-sync:' || $1, 0))`, accountID).Scan(&locked); err != nil {
		conn.Release()
		return nil, err
	}
	if !locked {
		conn.Release()
		return nil, ErrSyncInProgress
	}
	return func() {
		releaseCtx := context.WithoutCancel(ctx)
		if _, err := conn.Exec(releaseCtx, `SELECT pg_advisory_unlock(hashtextextended('email-sync:' || $1, 0))`, accountID); err != nil {
			// Closing the connection ends the session and with it the lock, so a
			// failed unlock can never leave a pooled connection holding it.
			_ = conn.Hijack().Close(releaseCtx)
			return
		}
		conn.Release()
	}, nil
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
	var provider, address string
	var settingsRaw []byte
	q := s.database.Querier()
	err := q.QueryRow(ctx, `SELECT provider,from_address::text,settings FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid AND channel='email' AND status='active'`, accountID, orgID).Scan(&provider, &address, &settingsRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return syncPlan{}, ErrAccountNotSyncable
	}
	if err != nil {
		return syncPlan{}, err
	}
	credentials, err := s.loadCredentials(ctx, accountID)
	if err != nil {
		return syncPlan{}, err
	}
	adapter, err := email.ForProviderWithDeps(provider, s.deps)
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
	account := email.Account{ID: accountID, OrgID: orgID, Provider: provider, Address: address, Settings: settingsRaw}
	scope, err := scopeResolver.SyncScope(ctx, account)
	if err != nil {
		return syncPlan{}, err
	}
	plan := syncPlan{syncer: syncer, account: account, credentials: credentials, scope: scope}
	var cursor email.SyncCursor
	err = q.QueryRow(ctx, `SELECT cursor_value FROM provider_sync_state WHERE account_id=$1::uuid AND sync_scope=$2`, accountID, scope).Scan(&cursor.Value)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return syncPlan{}, err
	default:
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
	_, err := s.database.Querier().Exec(context.WithoutCancel(ctx), `INSERT INTO provider_sync_state(account_id,org_id,sync_scope,last_attempt_at,status,consecutive_failures,detail) VALUES($1::uuid,$2::uuid,$3,now(),'error',1,$4) ON CONFLICT(account_id,sync_scope) DO UPDATE SET last_attempt_at=now(),consecutive_failures=provider_sync_state.consecutive_failures+1,status=CASE WHEN provider_sync_state.consecutive_failures+1>=3 THEN 'error' ELSE 'degraded' END,detail=EXCLUDED.detail`, accountID, orgID, scope, detail)
	return err
}

func (s *EmailSyncer) loadCredentials(ctx context.Context, accountID string) (email.Credentials, error) {
	rows, err := s.database.Querier().Query(ctx, `SELECT credential_key,secret_ciphertext FROM channel_credentials WHERE account_id=$1::uuid`, accountID)
	if err != nil {
		return email.Credentials{}, err
	}
	defer rows.Close()
	creds := email.Credentials{Values: make(map[string]string)}
	for rows.Next() {
		var kind, sealed string
		if err = rows.Scan(&kind, &sealed); err != nil {
			return email.Credentials{}, err
		}
		plain, e := s.secrets.Open(sealed)
		if e != nil {
			return email.Credentials{}, e
		}
		creds.Values[kind] = plain
	}
	return creds, rows.Err()
}

func (s *EmailSyncer) storeInbound(ctx context.Context, orgID, accountID string, message email.InboundMessage) error {
	for i := range message.Attachments {
		if message.Attachments[i].Content != nil {
			defer message.Attachments[i].Content.Close()
		}
	}
	thread := message.ProviderThreadID
	threadRefs := append([]string(nil), message.References...)
	if message.InReplyTo != "" {
		threadRefs = append(threadRefs, message.InReplyTo)
	}
	date := message.Date
	if date.IsZero() {
		date = clock.Real{}.Now().UTC()
	}
	var conversationID string
	var storedKeys []string
	err := s.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if thread == "" && len(threadRefs) > 0 {
			var existingThread string
			err := tx.QueryRow(ctx, `SELECT COALESCE(c.provider_thread_id, refs.message_id)
				FROM unnest($3::text[]) WITH ORDINALITY AS refs(message_id, position)
				JOIN messages m ON m.account_id=$1::uuid AND m.org_id=$2::uuid AND m.internet_message_id=refs.message_id
				JOIN conversations c ON c.id=m.conversation_id
				ORDER BY refs.position LIMIT 1`, accountID, orgID, threadRefs).Scan(&existingThread)
			if err == nil {
				thread = existingThread
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if thread == "" && len(message.References) > 0 {
			thread = message.References[0]
		}
		if thread == "" {
			thread = message.InReplyTo
		}
		if thread == "" {
			thread = message.InternetMessageID
		}
		if thread == "" {
			thread = message.ProviderMessageID
		}
		if err := tx.QueryRow(ctx, `INSERT INTO conversations(org_id,account_id,channel,provider_thread_id,subject,status,last_message_at,first_inbound_at) VALUES($1::uuid,$2::uuid,'email',$3,$4,'open',$5,$5) ON CONFLICT(account_id,provider_thread_id) DO UPDATE SET updated_at=now() RETURNING id::text`, orgID, accountID, thread, message.Subject, date).Scan(&conversationID); err != nil {
			return err
		}
		refs := message.References
		if refs == nil {
			refs = []string{}
		}
		to := make([]string, 0, len(message.To))
		for _, recipient := range message.To {
			to = append(to, recipient.Address)
		}
		cc := make([]string, 0, len(message.Cc))
		for _, recipient := range message.Cc {
			cc = append(cc, recipient.Address)
		}
		headers, _ := json.Marshal(message.Headers)
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,provider_message_id,internet_message_id,in_reply_to,thread_references,headers,from_addr,from_name,to_addrs,cc_addrs,subject,body_text,body_html,body_truncated,text_truncated_at,sent_at) VALUES($1::uuid,$2::uuid,$3::uuid,'inbound','email',$4,NULLIF($5,''),NULLIF($6,''),$7,$8::jsonb,$9::citext,$10,$11::citext[],$12::citext[],$13,$14,$15,$16,NULLIF($17,0),$18) ON CONFLICT(account_id,provider_message_id) DO NOTHING RETURNING id::text`, orgID, conversationID, accountID, message.ProviderMessageID, message.InternetMessageID, message.InReplyTo, refs, string(headers), message.From.Address, message.From.DisplayName, to, cc, message.Subject, message.TextBody, message.HTMLBody, message.BodyTruncated, message.TruncatedAt, date).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return email.ErrDuplicate
		}
		if err != nil {
			return err
		}
		if err := reopenConversationForInbound(ctx, tx, orgID, conversationID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE conversations SET message_count=message_count+1,unread_count=unread_count+1,last_message_at=GREATEST(COALESCE(last_message_at,$2),$2),first_inbound_at=LEAST(COALESCE(first_inbound_at,$2),$2) WHERE id=$1::uuid`, conversationID, date); err != nil {
			return err
		}
		storedKeys, err = s.storeInboundAttachments(ctx, tx, orgID, conversationID, id, message.Attachments)
		if err != nil {
			return err
		}
		if sender, ok := emailSender(message.From.Address, message.From.DisplayName); ok {
			if err := linkConversationContact(ctx, tx, orgID, conversationID, sender); err != nil {
				return err
			}
		}
		return applyEscalationRules(ctx, tx, orgID, conversationID, id, message.Subject+"\n"+message.TextBody)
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
