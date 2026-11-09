package contacts

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

func (r *PostgresRepository) FieldDefinitions(ctx context.Context, org string) ([]FieldDefinition, error) {
	rows, err := r.q.Query(ctx, `SELECT id::text,name,field_type,choices FROM contact_custom_field_definitions WHERE org_id=$1::uuid ORDER BY name`, org)
	if err != nil {
		return nil, fmt.Errorf("contacts: list field definitions: %w", err)
	}
	defer rows.Close()
	items := []FieldDefinition{}
	for rows.Next() {
		var item FieldDefinition
		var raw []byte
		if err := rows.Scan(&item.ID, &item.Name, &item.Type, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &item.Choices); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) CreateFieldDefinition(ctx context.Context, org string, field FieldDefinition) (string, error) {
	choices, err := json.Marshal(field.Choices)
	if err != nil {
		return "", err
	}
	var id string
	err = r.q.QueryRow(ctx, `INSERT INTO contact_custom_field_definitions(org_id,name,field_type,choices) VALUES($1::uuid,$2,$3,$4::jsonb) RETURNING id::text`, org, field.Name, field.Type, string(choices)).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return "", invalid("custom field name already exists")
		}
		return "", fmt.Errorf("contacts: create field definition: %w", err)
	}
	return id, nil
}

func (r *PostgresRepository) SetLifecycle(ctx context.Context, org, id, stage, actor string) error {
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var previous string
		if err := tx.QueryRow(ctx, `SELECT lifecycle_stage FROM customers WHERE org_id=$1::uuid AND id=$2::uuid AND status='active' AND merged_into IS NULL FOR UPDATE`, org, id).Scan(&previous); db.IsNotFound(err) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if previous == stage {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE customers SET lifecycle_stage=$3 WHERE org_id=$1::uuid AND id=$2::uuid`, org, id, stage); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO contact_lifecycle_events(org_id,contact_id,previous_stage,new_stage,actor_user_id) VALUES($1::uuid,$2::uuid,$3,$4,$5::uuid)`, org, id, previous, stage, actor)
		return err
	})
	if err != nil {
		return fmt.Errorf("contacts: change lifecycle: %w", err)
	}
	return nil
}

func (r *PostgresRepository) Timeline(ctx context.Context, org, id string, before time.Time, beforeID string, limit int) (TimelinePage, error) {
	if _, err := r.Get(ctx, org, id); err != nil {
		return TimelinePage{}, err
	}
	rows, err := r.q.Query(ctx, `SELECT id,kind,at,title,body FROM (
		SELECT v.id::text,'conversation'::text kind,COALESCE(v.last_message_at,v.created_at) at,COALESCE(v.subject,'Conversation') title,''::text body FROM conversations v WHERE v.org_id=$1::uuid AND v.customer_id=$2::uuid
		UNION ALL SELECT n.id::text,'note',n.created_at,'Conversation note',n.body FROM conversation_notes n JOIN conversations v ON v.id=n.conversation_id AND v.org_id=n.org_id WHERE n.org_id=$1::uuid AND v.customer_id=$2::uuid
		UNION ALL SELECT e.id::text,'lifecycle',e.created_at,'Lifecycle: '||e.new_stage,COALESCE(e.previous_stage,'') FROM contact_lifecycle_events e WHERE e.org_id=$1::uuid AND e.contact_id=$2::uuid
	) t WHERE ($3::timestamptz IS NULL OR (at,id)<($3,$4)) ORDER BY at DESC,id DESC LIMIT $5`, org, id, nullTime(before), beforeID, limit+1)
	if err != nil {
		return TimelinePage{}, fmt.Errorf("contacts: timeline: %w", err)
	}
	defer rows.Close()
	page := TimelinePage{Items: []TimelineItem{}}
	for rows.Next() {
		var item TimelineItem
		if err := rows.Scan(&item.ID, &item.Kind, &item.At, &item.Title, &item.Body); err != nil {
			return TimelinePage{}, err
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return TimelinePage{}, err
	}
	if len(page.Items) > limit {
		last := page.Items[limit-1]
		page.Items = page.Items[:limit]
		page.NextCursor = last.At.UTC().Format(time.RFC3339Nano) + "|" + last.ID
	}
	return page, nil
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func (r *PostgresRepository) ImportCSV(ctx context.Context, org, importID string, hash [32]byte, inputs []Input, rowErrors []ImportRowError) (ImportResult, error) {
	result := ImportResult{Errors: append([]ImportRowError{}, rowErrors...)}
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "contact-import:"+org+":"+importID); err != nil {
			return err
		}
		var oldHash []byte
		var oldResult []byte
		err := tx.QueryRow(ctx, `SELECT content_hash,result FROM contact_imports WHERE org_id=$1::uuid AND import_id=$2::uuid FOR UPDATE`, org, importID).Scan(&oldHash, &oldResult)
		if err == nil {
			if !equalBytes(oldHash, hash[:]) {
				return ErrImportConflict
			}
			return json.Unmarshal(oldResult, &result)
		}
		if !errors.Is(err, db.ErrNoRows) {
			return err
		}
		for i, input := range inputs {
			var id string
			err := tx.QueryRow(ctx, `INSERT INTO customers(org_id,display_name,company,notes,source_channel,tags,custom_fields) VALUES($1::uuid,$2,$3,$4,'import',$5,$6::jsonb) RETURNING id::text`, org, input.DisplayName, input.Company, input.Notes, input.Tags, "{}").Scan(&id)
			if err != nil {
				return err
			}
			result.Created++
			duplicate := false
			for _, identity := range []struct{ kind, value string }{{"email", input.Email}, {"phone", input.Phone}} {
				if identity.value == "" {
					continue
				}
				var identityID string
				err := tx.QueryRow(ctx, `INSERT INTO customer_identities(org_id,customer_id,kind,value,raw_value,channel,verified_by,verified_at) VALUES($1::uuid,$2::uuid,$3,$4,$4,'import','user',now()) ON CONFLICT(org_id,kind,value) DO NOTHING RETURNING id::text`, org, id, identity.kind, identity.value).Scan(&identityID)
				if errors.Is(err, db.ErrNoRows) {
					duplicate = true
					break
				}
				if err != nil {
					return err
				}
			}
			if duplicate {
				result.Created--
				row := input.csvRow
				if row == 0 {
					row = i + 2
				}
				result.Errors = append(result.Errors, ImportRowError{Row: row, Error: "email or phone already belongs to a contact"})
				if _, err := tx.Exec(ctx, `DELETE FROM customers WHERE org_id=$1::uuid AND id=$2::uuid`, org, id); err != nil {
					return err
				}
			} else if _, err := tx.Exec(ctx, `INSERT INTO contact_lifecycle_events(org_id,contact_id,new_stage) VALUES($1::uuid,$2::uuid,'lead')`, org, id); err != nil {
				return err
			}
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO contact_imports(org_id,import_id,content_hash,result) VALUES($1::uuid,$2::uuid,$3,$4::jsonb)`, org, importID, hash[:], string(encoded))
		return err
	})
	if err != nil {
		if errors.Is(err, ErrImportConflict) {
			return ImportResult{}, err
		}
		return ImportResult{}, fmt.Errorf("contacts: import CSV: %w", err)
	}
	return result, nil
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	return sha256.Sum256(a) == sha256.Sum256(b)
}

func (r *PostgresRepository) ExportCSV(ctx context.Context, org string) ([][]string, error) {
	rows, err := r.q.Query(ctx, `SELECT c.display_name,c.company,COALESCE((SELECT value FROM customer_identities i WHERE i.org_id=c.org_id AND i.customer_id=c.id AND i.kind='email' ORDER BY verified_at DESC NULLS LAST LIMIT 1),''),COALESCE((SELECT value FROM customer_identities i WHERE i.org_id=c.org_id AND i.customer_id=c.id AND i.kind='phone' ORDER BY verified_at DESC NULLS LAST LIMIT 1),''),c.notes FROM customers c WHERE c.org_id=$1::uuid AND c.status='active' AND c.merged_into IS NULL ORDER BY c.created_at,c.id`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := [][]string{{"display_name", "company", "email", "phone", "notes"}}
	for rows.Next() {
		var row []string
		var a, b, c, d, e string
		if err := rows.Scan(&a, &b, &c, &d, &e); err != nil {
			return nil, err
		}
		row = []string{a, b, c, d, e}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *PostgresRepository) Merge(ctx context.Context, org, source, target, actor, reason string) error {
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		rows, err := tx.Query(ctx, `SELECT id::text,(merged_into IS NOT NULL) FROM customers WHERE org_id=$1::uuid AND id IN ($2::uuid,$3::uuid) ORDER BY id FOR UPDATE`, org, source, target)
		if err != nil {
			return err
		}
		found := map[string]bool{}
		for rows.Next() {
			var id string
			var merged bool
			if err := rows.Scan(&id, &merged); err != nil {
				rows.Close()
				return err
			}
			found[id] = merged
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if _, ok := found[source]; !ok {
			return ErrNotFound
		}
		if _, ok := found[target]; !ok {
			return ErrNotFound
		}
		if found[source] {
			return ErrAlreadyMerged
		}
		if _, err := tx.Exec(ctx, `INSERT INTO contact_merges(org_id,source_contact_id,target_contact_id,actor_user_id,reason,moved_identity_ids)
			SELECT $1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,COALESCE(array_agg(i.id) FILTER (WHERE i.id IS NOT NULL),ARRAY[]::uuid[])
			FROM customers c LEFT JOIN customer_identities i ON i.org_id=c.org_id AND i.customer_id=c.id
			WHERE c.org_id=$1::uuid AND c.id=$2::uuid GROUP BY c.id`, org, source, target, actor, reason); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE customer_identities SET customer_id=$3::uuid WHERE org_id=$1::uuid AND customer_id=$2::uuid`, org, source, target); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE conversations SET customer_id=$3::uuid WHERE org_id=$1::uuid AND customer_id=$2::uuid`, org, source, target); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE customers SET merged_into=$3::uuid,merged_at=now(),merge_reason=$4,status='archived' WHERE org_id=$1::uuid AND id=$2::uuid`, org, source, target, reason); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("contacts: merge contacts: %w", err)
	}
	return nil
}
