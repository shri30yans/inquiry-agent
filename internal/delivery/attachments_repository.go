package delivery

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type attachmentRepository struct{}

type stagedAttachment struct {
	StorageKey, Filename, ContentType, Status string
	SizeBytes                                 int64
}

func (attachmentRepository) conversationChannel(ctx context.Context, q db.Querier, conversationID, orgID string) (string, error) {
	var channel string
	err := q.QueryRow(ctx, `SELECT channel FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid`, conversationID, orgID).Scan(&channel)
	return channel, err
}

func (attachmentRepository) insert(ctx context.Context, q db.Querier, in Attachment, orgID, conversationID, uploadedBy string, checksum string) error {
	_, err := q.Exec(ctx, `INSERT INTO message_attachments(id,org_id,conversation_id,storage_key,filename,content_type,size_bytes,checksum_sha256,status,uploaded_by,expires_at)
		VALUES($1::uuid,$2::uuid,$3::uuid,$1::uuid,$4,$5,$6,$7,'staged',$8::uuid,now()+interval '24 hours')`, in.ID, orgID, conversationID, in.Filename, in.ContentType, in.SizeBytes, checksum, uploadedBy)
	return err
}

func (attachmentRepository) reserve(ctx context.Context, tx db.Querier, ids []string, orgID, conversationID string) ([]Attachment, error) {
	rows, err := tx.Query(ctx, `UPDATE message_attachments SET status='sending',expires_at=now()+interval '1 hour' WHERE id=ANY($1::uuid[]) AND org_id=$2::uuid AND conversation_id=$3::uuid AND message_id IS NULL AND status='staged' AND expires_at>now() RETURNING id::text,storage_key::text,filename,content_type,size_bytes`, ids, orgID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Attachment, 0, len(ids))
	for rows.Next() {
		var item Attachment
		if err := rows.Scan(&item.ID, &item.StorageKey, &item.Filename, &item.ContentType, &item.SizeBytes); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (attachmentRepository) release(ctx context.Context, q db.Querier, ids []string) error {
	_, err := q.Exec(ctx, `UPDATE message_attachments SET status='staged',expires_at=now()+interval '24 hours' WHERE id=ANY($1::uuid[]) AND status='sending' AND message_id IS NULL`, ids)
	return err
}

func (attachmentRepository) download(ctx context.Context, q db.Querier, id, orgID string) (Attachment, error) {
	var item Attachment
	err := q.QueryRow(ctx, `SELECT storage_key::text,filename,content_type,size_bytes,status FROM message_attachments WHERE id=$1::uuid AND org_id=$2::uuid AND message_id IS NOT NULL`, id, orgID).Scan(&item.StorageKey, &item.Filename, &item.ContentType, &item.SizeBytes, &item.Status)
	return item, err
}

func (attachmentRepository) expired(ctx context.Context, q db.Querier, limit int) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT id::text FROM message_attachments WHERE status IN ('staged','sending') AND expires_at<=now() ORDER BY expires_at,id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (attachmentRepository) deleteExpired(ctx context.Context, tx db.Querier, id string) (string, error) {
	var key string
	err := tx.QueryRow(ctx, `DELETE FROM message_attachments WHERE id=$1::uuid AND status IN ('staged','sending') AND expires_at<=now() RETURNING storage_key::text`, id).Scan(&key)
	return key, err
}
