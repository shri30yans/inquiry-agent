package templates

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type PostgresRepository struct{ q db.Querier }

func NewPostgresRepository(q db.Querier) (*PostgresRepository, error) {
	if q == nil {
		return nil, errors.New("templates: database querier is required")
	}
	return &PostgresRepository{q: q}, nil
}

func (r *PostgresRepository) ListEmailReplies(ctx context.Context, org string) ([]EmailReply, error) {
	rows, err := r.q.Query(ctx, `SELECT id::text,label::text,subject,body_text FROM email_reply_templates WHERE org_id=$1::uuid ORDER BY label`, org)
	if err != nil {
		return nil, fmt.Errorf("templates: list email replies: %w", err)
	}
	defer rows.Close()
	items := make([]EmailReply, 0)
	for rows.Next() {
		var item EmailReply
		if err := rows.Scan(&item.ID, &item.Label, &item.Subject, &item.Body); err != nil {
			return nil, fmt.Errorf("templates: scan email reply: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("templates: read email replies: %w", err)
	}
	return items, nil
}

func (r *PostgresRepository) CreateEmailReply(ctx context.Context, org, actor string, input EmailReplyInput) (string, error) {
	var id string
	err := r.q.QueryRow(ctx, `INSERT INTO email_reply_templates(org_id,label,subject,body_text,created_by) VALUES($1::uuid,$2,$3,$4,NULLIF($5,'')::uuid) RETURNING id::text`, org, input.Label, input.Subject, input.Body, actor).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if isUnique(err) {
		return "", ErrConflict
	}
	if err != nil {
		return "", fmt.Errorf("templates: create email reply: %w", err)
	}
	return id, nil
}

func (r *PostgresRepository) UpdateEmailReply(ctx context.Context, org, id string, input EmailReplyInput) error {
	err := r.q.QueryRow(ctx, `UPDATE email_reply_templates SET label=$3,subject=$4,body_text=$5 WHERE id=$1::uuid AND org_id=$2::uuid RETURNING id`, id, org, input.Label, input.Subject, input.Body).Scan(new(string))
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return fmt.Errorf("templates: update email reply: %w", err)
	}
	return nil
}

func (r *PostgresRepository) DeleteEmailReply(ctx context.Context, org, id string) error {
	result, err := r.q.Exec(ctx, `DELETE FROM email_reply_templates WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	if err != nil {
		return fmt.Errorf("templates: delete email reply: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) ListWhatsApp(ctx context.Context, org string) ([]WhatsApp, error) {
	rows, err := r.q.Query(ctx, `SELECT t.id::text,t.account_id::text,a.display_name,a.from_address::text,t.label,t.provider_template_name,t.language,t.body_parameter_count FROM message_templates t JOIN channel_accounts a ON a.id=t.account_id WHERE t.org_id=$1::uuid AND a.org_id=$1::uuid AND a.channel='whatsapp' ORDER BY a.display_name,t.label,t.language`, org)
	if err != nil {
		return nil, fmt.Errorf("templates: list WhatsApp references: %w", err)
	}
	defer rows.Close()
	items := make([]WhatsApp, 0)
	for rows.Next() {
		var item WhatsApp
		if err := rows.Scan(&item.ID, &item.AccountID, &item.AccountName, &item.AccountAddress, &item.Label, &item.ProviderTemplateName, &item.Language, &item.BodyParameterCount); err != nil {
			return nil, fmt.Errorf("templates: scan WhatsApp reference: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("templates: read WhatsApp references: %w", err)
	}
	return items, nil
}

func (r *PostgresRepository) CreateWhatsApp(ctx context.Context, org string, input WhatsAppInput) (string, error) {
	var id string
	err := r.q.QueryRow(ctx, `INSERT INTO message_templates(org_id,account_id,label,provider_template_name,language,body_parameter_count) SELECT $1::uuid,a.id,$3,$4,$5,$6 FROM channel_accounts a WHERE a.id=$2::uuid AND a.org_id=$1::uuid AND a.channel='whatsapp' RETURNING id::text`, org, input.AccountID, input.Label, input.ProviderTemplateName, input.Language, input.BodyParameterCount).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAccountNotFound
	}
	if isUnique(err) {
		return "", ErrConflict
	}
	if err != nil {
		return "", fmt.Errorf("templates: create WhatsApp reference: %w", err)
	}
	return id, nil
}

func (r *PostgresRepository) UpdateWhatsApp(ctx context.Context, org, id string, input WhatsAppInput) error {
	err := r.q.QueryRow(ctx, `UPDATE message_templates t SET account_id=a.id,label=$4,provider_template_name=$5,language=$6,body_parameter_count=$7 FROM channel_accounts a WHERE t.id=$1::uuid AND t.org_id=$2::uuid AND a.id=$3::uuid AND a.org_id=$2::uuid AND a.channel='whatsapp' RETURNING t.id`, id, org, input.AccountID, input.Label, input.ProviderTemplateName, input.Language, input.BodyParameterCount).Scan(new(string))
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if isUnique(err) {
		return ErrConflict
	}
	if err != nil {
		return fmt.Errorf("templates: update WhatsApp reference: %w", err)
	}
	return nil
}

func (r *PostgresRepository) DeleteWhatsApp(ctx context.Context, org, id string) error {
	result, err := r.q.Exec(ctx, `DELETE FROM message_templates WHERE id=$1::uuid AND org_id=$2::uuid`, id, org)
	if err != nil {
		return fmt.Errorf("templates: delete WhatsApp reference: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func isUnique(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) && postgresError.Code == "23505"
}
