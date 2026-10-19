// Package channels owns persistence for connected workspace accounts.
package channels

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

var (
	// ErrNotFound means the account does not belong to the requested workspace.
	ErrNotFound = errors.New("channels: account not found")
	// ErrDuplicateAddress marks an address already linked to a workspace.
	ErrDuplicateAddress = errors.New("channels: address already linked")
)

// Account is the channel account data needed by the API and provider adapters.
type Account struct {
	ID                   string
	Channel              string
	Provider             string
	Status               string
	Name                 string
	Address              string
	Capabilities         []byte
	Settings             []byte
	CreatedAt            time.Time
	InboxStatus          string
	OutboxStatus         string
	HandlingPolicyID     string
	HandlingPolicyName   string
	HandlingResponseMode string
	HandlingAgentID      *string
	HandlingAgentName    *string
}

// NewAccount contains the data persisted when a channel is first connected.
type NewAccount struct {
	Channel      string
	Provider     string
	Name         string
	Address      string
	Settings     []byte
	Capabilities []byte
	Credentials  map[string]string
}

// UpdateAccount contains editable channel data and already-encrypted credentials.
type UpdateAccount struct {
	Channel     string
	Part        string
	Name        string
	Address     string
	Settings    []byte
	Credentials map[string]string
}

// TransactionRunner keeps account creation and updates atomic with credentials.
type TransactionRunner interface {
	Tx(ctx context.Context, fn func(ctx context.Context, tx db.Querier) error) error
}

// PostgresRepository persists channel accounts and encrypted credentials.
type PostgresRepository struct {
	q  db.Querier
	tx TransactionRunner
}

// NewPostgresRepository constructs a PostgreSQL-backed channel repository.
func NewPostgresRepository(q db.Querier, tx TransactionRunner) (*PostgresRepository, error) {
	if q == nil || tx == nil {
		return nil, errors.New("channels: postgres repository needs a querier and transaction runner")
	}
	return &PostgresRepository{q: q, tx: tx}, nil
}

// List returns channel accounts owned by one workspace.
func (r *PostgresRepository) List(ctx context.Context, org string) ([]Account, error) {
	rows, err := r.q.Query(ctx, `SELECT ca.id::text,ca.channel,ca.provider,ca.status,ca.display_name,ca.from_address::text,ca.capabilities,ca.settings,ca.created_at,ca.inbox_status,ca.outbox_status,p.id::text,p.name,p.response_mode,p.agent_id::text,a.name
		FROM channel_accounts ca
		JOIN channel_policy_assignments assignment ON assignment.channel_account_id=ca.id AND assignment.org_id=ca.org_id AND assignment.is_default
		JOIN handling_policies p ON p.id=assignment.handling_policy_id AND p.org_id=ca.org_id
		LEFT JOIN agents a ON a.id=p.agent_id AND a.org_id=ca.org_id
		WHERE ca.org_id=$1::uuid ORDER BY ca.created_at,ca.id`, org)
	if err != nil {
		return nil, fmt.Errorf("channels: list: %w", err)
	}
	defer rows.Close()
	accounts := make([]Account, 0)
	for rows.Next() {
		var account Account
		if err := rows.Scan(&account.ID, &account.Channel, &account.Provider, &account.Status, &account.Name, &account.Address, &account.Capabilities, &account.Settings, &account.CreatedAt, &account.InboxStatus, &account.OutboxStatus, &account.HandlingPolicyID, &account.HandlingPolicyName, &account.HandlingResponseMode, &account.HandlingAgentID, &account.HandlingAgentName); err != nil {
			return nil, fmt.Errorf("channels: scan account: %w", err)
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("channels: read accounts: %w", err)
	}
	return accounts, nil
}

// Get returns a tenant-scoped account.
func (r *PostgresRepository) Get(ctx context.Context, org, id string) (Account, error) {
	var account Account
	err := r.q.QueryRow(ctx, `SELECT ca.id::text,ca.channel,ca.provider,ca.status,ca.display_name,ca.from_address::text,ca.capabilities,ca.settings,ca.created_at,ca.inbox_status,ca.outbox_status,p.id::text,p.name,p.response_mode,p.agent_id::text,a.name
		FROM channel_accounts ca
		JOIN channel_policy_assignments assignment ON assignment.channel_account_id=ca.id AND assignment.org_id=ca.org_id AND assignment.is_default
		JOIN handling_policies p ON p.id=assignment.handling_policy_id AND p.org_id=ca.org_id
		LEFT JOIN agents a ON a.id=p.agent_id AND a.org_id=ca.org_id
		WHERE ca.id=$1::uuid AND ca.org_id=$2::uuid`, id, org).
		Scan(&account.ID, &account.Channel, &account.Provider, &account.Status, &account.Name, &account.Address, &account.Capabilities, &account.Settings, &account.CreatedAt, &account.InboxStatus, &account.OutboxStatus, &account.HandlingPolicyID, &account.HandlingPolicyName, &account.HandlingResponseMode, &account.HandlingAgentID, &account.HandlingAgentName)
	if err != nil {
		if db.IsNotFound(err) {
			return Account{}, ErrNotFound
		}
		return Account{}, fmt.Errorf("channels: get account: %w", err)
	}
	return account, nil
}

// Create stores an account and its encrypted credentials atomically.
func (r *PostgresRepository) Create(ctx context.Context, org string, in NewAccount) (string, error) {
	var id string
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if err := tx.QueryRow(ctx, `INSERT INTO channel_accounts(org_id,channel,provider,status,display_name,from_address,settings,capabilities) VALUES($1::uuid,$2,$3,CASE WHEN $2='website' THEN 'active' ELSE 'unverified' END,$4,$5::citext,$6::jsonb,$7::jsonb) RETURNING id::text`, org, in.Channel, in.Provider, in.Name, in.Address, string(in.Settings), string(in.Capabilities)).Scan(&id); err != nil {
			return err
		}
		return saveCredentials(ctx, tx, id, in.Credentials)
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return "", ErrDuplicateAddress
		}
		return "", fmt.Errorf("channels: create: %w", err)
	}
	return id, nil
}

// Update persists account settings and encrypted credentials atomically.
func (r *PostgresRepository) Update(ctx context.Context, org, id string, in UpdateAccount) error {
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		query := updateQuery(in.Channel, in.Part)
		result, err := tx.Exec(ctx, query, id, org, in.Name, in.Address, string(in.Settings))
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return ErrNotFound
		}
		return saveCredentials(ctx, tx, id, in.Credentials)
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrDuplicateAddress
		}
		return fmt.Errorf("channels: update: %w", err)
	}
	return nil
}

// Credentials returns encrypted values by credential key for provider adapters.
func (r *PostgresRepository) Credentials(ctx context.Context, id string) (map[string]string, error) {
	rows, err := r.q.Query(ctx, `SELECT credential_key,secret_ciphertext FROM channel_credentials WHERE account_id=$1::uuid`, id)
	if err != nil {
		return nil, fmt.Errorf("channels: list credentials: %w", err)
	}
	defer rows.Close()
	credentials := make(map[string]string)
	for rows.Next() {
		var key, ciphertext string
		if err := rows.Scan(&key, &ciphertext); err != nil {
			return nil, fmt.Errorf("channels: scan credential: %w", err)
		}
		credentials[key] = ciphertext
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("channels: read credentials: %w", err)
	}
	return credentials, nil
}

// SetCredential stores an already-encrypted, channel-owned secret.
func (r *PostgresRepository) SetCredential(ctx context.Context, org, id, key, ciphertext string) error {
	result, err := r.q.Exec(ctx, `INSERT INTO channel_credentials(account_id,credential_key,secret_ciphertext)
		SELECT id,@key,@ciphertext FROM channel_accounts WHERE id=@accountID::uuid AND org_id=@orgID::uuid AND channel='website' AND provider='website_api'
		ON CONFLICT(account_id,credential_key) DO UPDATE SET secret_ciphertext=excluded.secret_ciphertext`, pgx.NamedArgs{
		"accountID": id, "orgID": org, "key": key, "ciphertext": ciphertext,
	})
	if err != nil {
		return fmt.Errorf("channels: store website credential: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordVerification updates the status fields after a provider check.
func (r *PostgresRepository) RecordVerification(ctx context.Context, org, id, channel, part string, detail error) error {
	var query string
	var args []any
	if detail != nil {
		switch {
		case channel == "email" && part == "outbox":
			query = `UPDATE channel_accounts SET outbox_status='needs_attention',last_error=$2,last_error_at=now() WHERE id=$1::uuid AND org_id=$3::uuid`
			args = []any{id, detail.Error(), org}
		case channel == "email" && part == "inbox":
			query = `UPDATE channel_accounts SET inbox_status='needs_attention',status='needs_attention',last_error=$2,last_error_at=now() WHERE id=$1::uuid AND org_id=$3::uuid`
			args = []any{id, detail.Error(), org}
		default:
			query = `UPDATE channel_accounts SET status='needs_attention',last_error=$2,last_error_at=now() WHERE id=$1::uuid AND org_id=$3::uuid`
			args = []any{id, detail.Error(), org}
		}
	} else {
		switch {
		case channel == "email" && part == "inbox":
			query = `UPDATE channel_accounts SET inbox_status='connected',status='active',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
			args = []any{id, org}
		case channel == "email" && part == "outbox":
			query = `UPDATE channel_accounts SET outbox_status='connected',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
			args = []any{id, org}
		case channel == "email":
			query = `UPDATE channel_accounts SET inbox_status='connected',outbox_status='connected',status='active',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
			args = []any{id, org}
		default:
			query = `UPDATE channel_accounts SET status='active',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
			args = []any{id, org}
		}
	}
	result, err := r.q.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("channels: update verification state: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func saveCredentials(ctx context.Context, tx db.Querier, accountID string, credentials map[string]string) error {
	for key, ciphertext := range credentials {
		if ciphertext == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO channel_credentials(account_id,credential_key,secret_ciphertext) VALUES($1::uuid,$2,$3) ON CONFLICT(account_id,credential_key) DO UPDATE SET secret_ciphertext=excluded.secret_ciphertext`, accountID, key, ciphertext); err != nil {
			return fmt.Errorf("channels: store credential %q: %w", key, err)
		}
	}
	return nil
}

func updateQuery(channel, part string) string {
	switch {
	case channel == "email" && part == "outbox":
		return `UPDATE channel_accounts SET display_name=$3,from_address=$4::citext,settings=$5::jsonb,outbox_status='not_connected',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
	case channel == "email" && part == "inbox":
		return `UPDATE channel_accounts SET display_name=$3,from_address=$4::citext,settings=$5::jsonb,status='unverified',inbox_status='not_connected',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
	case channel == "email":
		return `UPDATE channel_accounts SET display_name=$3,from_address=$4::citext,settings=$5::jsonb,status='unverified',inbox_status='not_connected',outbox_status='not_connected',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
	case channel == "website":
		return `UPDATE channel_accounts SET display_name=$3,settings=$5::jsonb,status='active',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid AND from_address=$4::citext`
	default:
		return `UPDATE channel_accounts SET display_name=$3,from_address=$4::citext,settings=$5::jsonb,status='unverified',last_error=NULL,last_error_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid`
	}
}
