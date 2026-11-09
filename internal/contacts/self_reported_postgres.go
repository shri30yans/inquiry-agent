package contacts

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// SaveSelfReportedWebsiteFields links only by submitted identities. It never
// matches a visitor to an existing contact by display name.
func (r *PostgresRepository) SaveSelfReportedWebsiteFields(ctx context.Context, org, accountID, conversationID string, fields SelfReportedWebsiteFields) (string, error) {
	var contactID string
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var conversationAccount string
		if err := tx.QueryRow(ctx, `SELECT account_id::text FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid AND channel='website' FOR UPDATE`, conversationID, org).Scan(&conversationAccount); err != nil || conversationAccount != accountID {
			return ErrNotFound
		}
		keys := make([]string, 0, 2)
		for _, item := range []struct{ kind, value string }{{"email", fields.Email}, {"phone", fields.Phone}} {
			if item.value != "" {
				keys = append(keys, "website-self-reported:"+org+":"+item.kind+":"+item.value)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT customer_id::text FROM customer_identities WHERE org_id=$1::uuid AND ((kind='email' AND value=$2) OR (kind='phone' AND value=$3)) ORDER BY customer_id::text FOR UPDATE`, org, fields.Email, fields.Phone)
		if err != nil {
			return err
		}
		for rows.Next() {
			var found string
			if err := rows.Scan(&found); err != nil {
				rows.Close()
				return err
			}
			if contactID != "" && contactID != found {
				rows.Close()
				return ErrDuplicateIdentity
			}
			contactID = found
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if contactID == "" {
			if err := tx.QueryRow(ctx, `SELECT COALESCE(cu.id::text,'') FROM conversations c LEFT JOIN customers cu ON cu.id=c.customer_id AND cu.org_id=c.org_id AND cu.status='active' AND cu.merged_into IS NULL WHERE c.id=$1::uuid AND c.org_id=$2::uuid AND c.account_id=$3::uuid`, conversationID, org, accountID).Scan(&contactID); err != nil {
				return err
			}
		}
		if contactID == "" {
			if err := tx.QueryRow(ctx, `INSERT INTO customers(org_id,display_name,source_channel) VALUES($1::uuid,COALESCE(NULLIF($2,''),'Website visitor'),'website') RETURNING id::text`, org, fields.Name).Scan(&contactID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO contact_lifecycle_events(org_id,contact_id,new_stage) VALUES($1::uuid,$2::uuid,'lead')`, org, contactID); err != nil {
				return err
			}
		} else if fields.Name != "" {
			if _, err := tx.Exec(ctx, `UPDATE customers SET display_name=$3 WHERE id=$1::uuid AND org_id=$2::uuid AND (display_name='' OR display_name='Website visitor')`, contactID, org, fields.Name); err != nil {
				return err
			}
		}
		for _, item := range []struct{ kind, value string }{{"email", fields.Email}, {"phone", fields.Phone}} {
			if item.value == "" {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO customer_identities(org_id,customer_id,kind,value,raw_value,channel,verified_by,verified_at) VALUES($1::uuid,$2::uuid,$3,$4,$4,'website','self-reported',NULL) ON CONFLICT(org_id,kind,value) DO NOTHING`, org, contactID, item.kind, item.value); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE conversations SET customer_id=$3::uuid WHERE id=$1::uuid AND org_id=$2::uuid AND account_id=$4::uuid`, conversationID, org, contactID, accountID); err != nil {
			return err
		}
		for _, field := range fields.QualificationFields {
			if _, err := tx.Exec(ctx, `INSERT INTO contact_field_values(org_id,contact_id,field_key,field_type,value,provenance)
				VALUES($1::uuid,$2::uuid,$3,$4,$5::jsonb,'self-reported')
				ON CONFLICT(org_id,contact_id,field_key) DO UPDATE SET field_type=EXCLUDED.field_type,value=EXCLUDED.value,provenance=EXCLUDED.provenance,updated_at=now()`, org, contactID, field.Key, field.Type, string(field.Value)); err != nil {
				return fmt.Errorf("contacts: save self-reported field: %w", err)
			}
		}
		return nil
	})
	if isUniqueViolation(err) {
		return "", ErrDuplicateIdentity
	}
	return contactID, err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
