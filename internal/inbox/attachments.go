package inbox

import (
	"context"
	"errors"
	"mime"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

func (s *EmailSyncer) storeInboundAttachments(ctx context.Context, tx db.Querier, orgID, conversationID, messageID string, attachments []email.Attachment) ([]string, error) {
	storedKeys := make([]string, 0, len(attachments))
	limit := s.deps.Limits.WithDefaults().MaxAttachmentBytes
	for _, attachment := range attachments {
		id := uuid.NewString()
		filename := safeAttachmentFilename(attachment.Filename)
		contentType := safeContentType(attachment.ContentType)
		status, detail := "failed", "Attachment content could not be stored."
		storageKey, checksum := "", ""
		size := attachment.Size
		if size < 0 {
			size = 0
		}
		if size > limit {
			status, detail = "too_large", "Attachment exceeds the configured size limit."
		} else if attachment.Content != nil && s.files != nil {
			info, err := s.files.Put(ctx, id, attachment.Content, limit)
			if errors.Is(err, blobstore.ErrTooLarge) {
				status, detail = "too_large", "Attachment exceeds the configured size limit."
			} else if err == nil {
				status, detail, size = "stored", "", info.Size
				storageKey, checksum = id, info.SHA256
				storedKeys = append(storedKeys, id)
			} else {
				status, detail = "failed", "Attachment content could not be stored."
				if s.deps.Log != nil {
					s.deps.Log.ErrorContext(ctx, "inbound email attachment storage failed", "org_id", orgID, "message_id", messageID, "error", err)
				}
			}
		} else if attachment.Content != nil && s.files == nil {
			detail = "Attachment storage is not configured."
		}
		if _, err := tx.Exec(ctx, `INSERT INTO message_attachments(id,org_id,conversation_id,message_id,storage_key,filename,content_type,size_bytes,checksum_sha256,inline_display,status,failure_detail) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,NULLIF($5,'')::uuid,$6,$7,$8,NULLIF($9,'')::text,$10,$11,NULLIF($12,''))`, id, orgID, conversationID, messageID, storageKey, filename, contentType, size, checksum, attachment.Inline, status, detail); err != nil {
			return storedKeys, err
		}
	}
	return storedKeys, nil
}

func (s *EmailSyncer) ExpireStagedAttachments(ctx context.Context, limit int) (int, error) {
	if s.files == nil {
		return 0, errors.New("inbox: attachment storage is not configured")
	}
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	rows, err := s.database.Querier().Query(ctx, `SELECT id::text FROM message_attachments WHERE status IN ('staged','sending') AND expires_at<=now() ORDER BY expires_at,id LIMIT $1`, limit)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	expired := 0
	for _, id := range ids {
		var key string
		err = s.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
			return tx.QueryRow(ctx, `DELETE FROM message_attachments WHERE id=$1::uuid AND status IN ('staged','sending') AND expires_at<=now() RETURNING storage_key::text`, id).Scan(&key)
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return expired, err
		}
		if err = s.files.Delete(ctx, key); err != nil {
			if s.deps.Log != nil {
				s.deps.Log.ErrorContext(ctx, "expired staged attachment could not be removed from storage", "attachment_id", id, "error", err)
			}
			continue
		}
		expired++
	}
	return expired, nil
}

func safeAttachmentFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	if name == "" || name == "." || name == "/" {
		name = "attachment.bin"
	}
	if utf8.RuneCountInString(name) > 255 {
		runes := []rune(name)
		name = string(runes[:255])
	}
	return name
}

func safeContentType(value string) string {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(value))
	if err != nil || mediaType == "" {
		return "application/octet-stream"
	}
	return mediaType
}
