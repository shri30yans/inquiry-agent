package contacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// TransactionRunner lets Create keep a contact and its identities atomic.
type TransactionRunner interface {
	Tx(ctx context.Context, fn func(txCtx context.Context, tx db.Querier) error) error
}

// PostgresRepository persists contacts and their customer identities.
type PostgresRepository struct {
	q  db.Querier
	tx TransactionRunner
}

// NewPostgresRepository constructs the PostgreSQL-backed contacts repository.
func NewPostgresRepository(q db.Querier, tx TransactionRunner) (*PostgresRepository, error) {
	if q == nil || tx == nil {
		return nil, errors.New("contacts: postgres repository needs a querier and transaction runner")
	}
	return &PostgresRepository{q: q, tx: tx}, nil
}

// List returns one tenant-scoped page of active contacts.
func (r *PostgresRepository) List(ctx context.Context, org, query string, limit, offset int) (ListResult, error) {
	rows, err := r.q.Query(ctx, `SELECT c.id::text,c.display_name,c.company,c.notes,c.tags,c.custom_fields,c.lifecycle_stage,COUNT(DISTINCT v.id)::int,MAX(m.sent_at),c.updated_at FROM customers c LEFT JOIN conversations v ON v.org_id=c.org_id AND v.customer_id=c.id LEFT JOIN messages m ON m.org_id=v.org_id AND m.conversation_id=v.id WHERE c.org_id=$1::uuid AND c.status='active' AND c.merged_into IS NULL AND ($2='' OR c.display_name ILIKE '%'||$2||'%' OR c.company ILIKE '%'||$2||'%' OR EXISTS(SELECT 1 FROM customer_identities i WHERE i.customer_id=c.id AND i.org_id=c.org_id AND i.value ILIKE '%'||$2||'%') OR EXISTS(SELECT 1 FROM unnest(c.tags) tag WHERE tag ILIKE '%'||$2||'%')) GROUP BY c.id ORDER BY c.updated_at DESC,c.id LIMIT $3 OFFSET $4`, org, query, limit+1, offset)
	if err != nil {
		return ListResult{}, fmt.Errorf("contacts: list: %w", err)
	}
	defer rows.Close()

	items := make([]Item, 0, limit+1)
	for rows.Next() {
		var item Item
		var custom []byte
		if err := rows.Scan(&item.ID, &item.DisplayName, &item.Company, &item.Notes, &item.Tags, &custom, &item.LifecycleStage, &item.ConversationCount, &item.LastActiveAt, &item.UpdatedAt); err != nil {
			return ListResult{}, fmt.Errorf("contacts: scan list item: %w", err)
		}
		item.CustomFields, err = decodeFields(custom)
		if err != nil {
			return ListResult{}, fmt.Errorf("contacts: decode custom fields: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, fmt.Errorf("contacts: read list: %w", err)
	}

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return ListResult{Items: items, HasMore: hasMore}, nil
}

// Create writes a contact and all supplied identities in one transaction.
func (r *PostgresRepository) Create(ctx context.Context, org string, in Input) (string, error) {
	fields, err := json.Marshal(in.CustomFields)
	if err != nil {
		return "", fmt.Errorf("contacts: encode custom fields: %w", err)
	}
	var id string
	err = r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if err := tx.QueryRow(ctx, `INSERT INTO customers(org_id,display_name,company,notes,source_channel,tags,custom_fields) VALUES($1::uuid,$2,$3,$4,'manual',$5,$6::jsonb) RETURNING id::text`, org, in.DisplayName, in.Company, in.Notes, in.Tags, string(fields)).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO contact_lifecycle_events(org_id,contact_id,new_stage) VALUES($1::uuid,$2::uuid,'lead')`, org, id); err != nil {
			return err
		}
		for _, item := range []struct{ kind, value string }{{"email", in.Email}, {"phone", in.Phone}} {
			if item.value == "" {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO customer_identities(org_id,customer_id,kind,value,raw_value,channel,verified_by,verified_at) VALUES($1::uuid,$2::uuid,$3,$4,$4,'manual','user',now())`, org, id, item.kind, item.value); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return "", ErrDuplicateIdentity
		}
		return "", fmt.Errorf("contacts: create: %w", err)
	}
	return id, nil
}

// Update writes the editable contact fields for one tenant-owned contact.
func (r *PostgresRepository) Update(ctx context.Context, org, id string, in Input) error {
	fields, err := json.Marshal(in.CustomFields)
	if err != nil {
		return fmt.Errorf("contacts: encode custom fields: %w", err)
	}
	result, err := r.q.Exec(ctx, `UPDATE customers SET display_name=$3,company=$4,notes=$5,tags=$6,custom_fields=$7::jsonb WHERE id=$1::uuid AND org_id=$2::uuid AND status='active' AND merged_into IS NULL`, id, org, in.DisplayName, in.Company, in.Notes, in.Tags, string(fields))
	if err != nil {
		return fmt.Errorf("contacts: update: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Get reads a contact with its identities and recent conversations.
func (r *PostgresRepository) Get(ctx context.Context, org, id string) (Detail, error) {
	var item Detail
	var raw []byte
	err := r.q.QueryRow(ctx, `SELECT id::text,display_name,company,notes,tags,custom_fields,lifecycle_stage,created_at,updated_at FROM customers WHERE id=$1::uuid AND org_id=$2::uuid AND status='active' AND merged_into IS NULL`, id, org).Scan(&item.ID, &item.DisplayName, &item.Company, &item.Notes, &item.Tags, &raw, &item.LifecycleStage, &item.CreatedAt, &item.UpdatedAt)
	if db.IsNotFound(err) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("contacts: get contact: %w", err)
	}
	item.CustomFields, err = decodeFields(raw)
	if err != nil {
		return Detail{}, fmt.Errorf("contacts: decode custom fields: %w", err)
	}
	item.FieldValues = []FieldValue{}
	fieldRows, err := r.q.Query(ctx, `SELECT field_key,field_type,value,provenance FROM contact_field_values WHERE org_id=$1::uuid AND contact_id=$2::uuid ORDER BY field_key`, org, id)
	if err != nil {
		return Detail{}, fmt.Errorf("contacts: list typed field values: %w", err)
	}
	for fieldRows.Next() {
		var field FieldValue
		if err := fieldRows.Scan(&field.Key, &field.Type, &field.Value, &field.Provenance); err != nil {
			fieldRows.Close()
			return Detail{}, err
		}
		item.FieldValues = append(item.FieldValues, field)
	}
	if err := fieldRows.Err(); err != nil {
		fieldRows.Close()
		return Detail{}, err
	}
	fieldRows.Close()

	item.Identities = []Identity{}
	rows, err := r.q.Query(ctx, `SELECT kind,value,COALESCE(channel,''),verified_by FROM customer_identities WHERE customer_id=$1::uuid AND org_id=$2::uuid ORDER BY kind,value`, id, org)
	if err != nil {
		return Detail{}, fmt.Errorf("contacts: list identities: %w", err)
	}
	for rows.Next() {
		var identity Identity
		if err := rows.Scan(&identity.Kind, &identity.Value, &identity.Channel, &identity.VerifiedBy); err != nil {
			rows.Close()
			return Detail{}, fmt.Errorf("contacts: scan identity: %w", err)
		}
		item.Identities = append(item.Identities, identity)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Detail{}, fmt.Errorf("contacts: read identities: %w", err)
	}
	rows.Close()

	item.Conversations = []Conversation{}
	rows, err = r.q.Query(ctx, `SELECT v.id::text,v.channel,v.subject,v.status,v.last_message_at,COALESCE((SELECT m.body_text FROM messages m WHERE m.conversation_id=v.id AND m.org_id=v.org_id ORDER BY m.sent_at DESC LIMIT 1),'') FROM conversations v WHERE v.org_id=$1::uuid AND v.customer_id=$2::uuid ORDER BY v.last_message_at DESC NULLS LAST LIMIT 100`, org, id)
	if err != nil {
		return Detail{}, fmt.Errorf("contacts: list conversations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var conversation Conversation
		if err := rows.Scan(&conversation.ID, &conversation.Channel, &conversation.Subject, &conversation.Status, &conversation.LastMessageAt, &conversation.Preview); err != nil {
			return Detail{}, fmt.Errorf("contacts: scan conversation: %w", err)
		}
		item.Conversations = append(item.Conversations, conversation)
	}
	if err := rows.Err(); err != nil {
		return Detail{}, fmt.Errorf("contacts: read conversations: %w", err)
	}
	return item, nil
}

// LinkVerifiedWebsiteIdentity verifies tenant and conversation ownership and links the identity atomically.
func (r *PostgresRepository) LinkVerifiedWebsiteIdentity(ctx context.Context, org, accountID, conversationID, externalID, email, name string) (string, error) {
	var customerID string
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var linkedAccount string
		if err := tx.QueryRow(ctx, `SELECT account_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid AND channel='website' FOR UPDATE`, conversationID, org).Scan(&linkedAccount); err != nil {
			return ErrNotFound
		}
		if linkedAccount != accountID {
			return ErrNotFound
		}
		providerValue := "website:" + accountID + ":" + externalID
		lockKeys := []string{"website-identity:" + org + ":" + providerValue}
		if email != "" {
			lockKeys = append(lockKeys, "website-email:"+org+":"+email)
		}
		sort.Strings(lockKeys)
		for _, key := range lockKeys {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); err != nil {
				return err
			}
		}
		if email != "" {
			err := tx.QueryRow(ctx, `SELECT customer_id::text FROM customer_identities WHERE org_id=$1::uuid AND kind='email' AND value=$2`, org, email).Scan(&customerID)
			if err != nil && !errors.Is(err, db.ErrNoRows) {
				return err
			}
		}
		var providerCustomer string
		providerErr := tx.QueryRow(ctx, `SELECT customer_id::text FROM customer_identities WHERE org_id=$1::uuid AND kind='provider_id' AND value=$2`, org, providerValue).Scan(&providerCustomer)
		if providerErr != nil && !errors.Is(providerErr, db.ErrNoRows) {
			return providerErr
		}
		if providerCustomer != "" {
			if customerID != "" && customerID != providerCustomer {
				return ErrDuplicateIdentity
			}
			customerID = providerCustomer
		}
		if customerID == "" {
			displayName := name
			if displayName == "" {
				displayName = "Website visitor"
			}
			if err := tx.QueryRow(ctx, `INSERT INTO customers(org_id,display_name,source_channel) VALUES($1::uuid,$2,'website') RETURNING id::text`, org, displayName).Scan(&customerID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO contact_lifecycle_events(org_id,contact_id,new_stage) VALUES($1::uuid,$2::uuid,'lead')`, org, customerID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO customer_identities(org_id,customer_id,kind,value,raw_value,channel,verified_by,verified_at)
			VALUES($1::uuid,$2::uuid,'provider_id',$3,$4,'website','verified_by_site',now()) ON CONFLICT(org_id,kind,value) DO NOTHING`, org, customerID, providerValue, externalID); err != nil {
			return err
		}
		if email != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO customer_identities(org_id,customer_id,kind,value,raw_value,channel,verified_by,verified_at)
			VALUES($1::uuid,$2::uuid,'email',$3,$3,'website','verified_by_site',now())
			ON CONFLICT(org_id,kind,value) DO UPDATE SET verified_by='verified_by_site',verified_at=now(),channel='website'`, org, customerID, email); err != nil {
				return err
			}
		}
		if name != "" {
			if _, err := tx.Exec(ctx, `UPDATE customers SET display_name=$3 WHERE id=$1::uuid AND org_id=$2::uuid AND display_name=''`, customerID, org, name); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE conversations SET customer_id=$3::uuid WHERE id=$1::uuid AND org_id=$2::uuid AND account_id=$4::uuid`, conversationID, org, customerID, accountID); err != nil {
			return err
		}
		return nil
	})
	return customerID, err
}

func decodeFields(raw []byte) (map[string]json.RawMessage, error) {
	fields := make(map[string]json.RawMessage)
	if len(raw) == 0 {
		return fields, nil
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	return fields, nil
}
