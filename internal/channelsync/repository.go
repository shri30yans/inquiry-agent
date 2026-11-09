package channelsync

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type repository struct {
	database *db.DB
}

type credential struct {
	key, ciphertext string
}

func (r repository) lockAccount(ctx context.Context, accountID string) (func(), error) {
	conn, err := r.database.Pool().Acquire(ctx)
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
			_ = conn.Hijack().Close(releaseCtx)
			return
		}
		conn.Release()
	}, nil
}

func (r repository) emailAccount(ctx context.Context, orgID, accountID string) (email.Account, error) {
	var account email.Account
	account.ID, account.OrgID = accountID, orgID
	err := r.database.Querier().QueryRow(ctx, `SELECT provider,from_address::text,settings FROM channel_accounts WHERE id=$1::uuid AND org_id=$2::uuid AND channel='email' AND status='active'`, accountID, orgID).Scan(&account.Provider, &account.Address, &account.Settings)
	if errors.Is(err, pgx.ErrNoRows) {
		return email.Account{}, ErrAccountNotSyncable
	}
	if err != nil {
		return email.Account{}, err
	}
	return account, nil
}

func (r repository) syncCursor(ctx context.Context, accountID, scope string) (string, bool, error) {
	var cursor string
	err := r.database.Querier().QueryRow(ctx, `SELECT cursor_value FROM provider_sync_state WHERE account_id=$1::uuid AND sync_scope=$2`, accountID, scope).Scan(&cursor)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return cursor, err == nil, err
}

func (r repository) credentials(ctx context.Context, accountID string) ([]credential, error) {
	rows, err := r.database.Querier().Query(ctx, `SELECT credential_key,secret_ciphertext FROM channel_credentials WHERE account_id=$1::uuid`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []credential
	for rows.Next() {
		var row credential
		if err := rows.Scan(&row.key, &row.ciphertext); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r repository) recordSyncSuccess(ctx context.Context, orgID, accountID, scope, cursor string) error {
	_, err := r.database.Querier().Exec(ctx, `INSERT INTO provider_sync_state(account_id,org_id,sync_scope,cursor_value,last_attempt_at,last_success_at,status,consecutive_failures) VALUES($1::uuid,$2::uuid,$3,$4,now(),now(),'healthy',0) ON CONFLICT(account_id,sync_scope) DO UPDATE SET cursor_value=excluded.cursor_value,last_attempt_at=now(),last_success_at=now(),status='healthy',consecutive_failures=0,detail=NULL`, accountID, orgID, scope, cursor)
	return err
}

func (r repository) recordSyncFailure(ctx context.Context, orgID, accountID, scope, detail string) error {
	_, err := r.database.Querier().Exec(ctx, `INSERT INTO provider_sync_state(account_id,org_id,sync_scope,last_attempt_at,status,consecutive_failures,detail) VALUES($1::uuid,$2::uuid,$3,now(),'error',1,$4) ON CONFLICT(account_id,sync_scope) DO UPDATE SET last_attempt_at=now(),consecutive_failures=provider_sync_state.consecutive_failures+1,status=CASE WHEN provider_sync_state.consecutive_failures+1>=3 THEN 'error' ELSE 'degraded' END,detail=EXCLUDED.detail`, accountID, orgID, scope, detail)
	return err
}

func (r repository) resolveWhatsAppAccount(ctx context.Context, q db.Querier, key string) (whatsappAccount, error) {
	var account whatsappAccount
	err := q.QueryRow(ctx, `SELECT id::text, org_id::text, from_address::text, status FROM channel_accounts WHERE channel = 'whatsapp' AND provider = $1 AND settings->>'phone_number_id' = $2 FOR SHARE`, whatsappProvider, key).Scan(&account.id, &account.orgID, &account.address, &account.status)
	return account, err
}

func (r repository) startProviderEvent(ctx context.Context, q db.Querier, account whatsappAccount, event messaging.WebhookEvent, payload string) (string, bool, error) {
	var eventID string
	err := q.QueryRow(ctx, `INSERT INTO provider_events(org_id,account_id,provider,delivery_id,event_type,payload,signature_verified,status,attempts) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6::jsonb,true,'processing',1) ON CONFLICT(org_id,provider,delivery_id) DO NOTHING RETURNING id::text`, account.orgID, account.id, whatsappProvider, event.DeliveryID, event.Type, payload).Scan(&eventID)
	if err == nil {
		return eventID, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	var status string
	err = q.QueryRow(ctx, `SELECT id::text,status FROM provider_events WHERE org_id=$1::uuid AND provider=$2 AND delivery_id=$3 FOR UPDATE`, account.orgID, whatsappProvider, event.DeliveryID).Scan(&eventID, &status)
	if err != nil {
		return "", false, err
	}
	if status != "received" {
		return eventID, false, nil
	}
	if _, err = q.Exec(ctx, `UPDATE provider_events SET status='processing',attempts=attempts+1,last_error=NULL WHERE id=$1::uuid`, eventID); err != nil {
		return "", false, err
	}
	return eventID, true, nil
}

func (r repository) setProviderEventStatus(ctx context.Context, q db.Querier, eventID, status, detail string) error {
	_, err := q.Exec(ctx, `UPDATE provider_events SET status=$2,processed_at=CASE WHEN $2 IN ('processed','ignored') THEN now() ELSE processed_at END,last_error=NULLIF($3,'') WHERE id=$1::uuid`, eventID, status, detail)
	return err
}
