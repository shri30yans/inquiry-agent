package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/inbox"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var errInvalidAttachmentSelection = inbox.ErrInvalidAttachmentSelection

func (s *Server) loadStagedEmailAttachments(ctx context.Context, org, conversationID string, attachmentIDs []string) ([]stagedEmailAttachment, error) {
	if len(attachmentIDs) == 0 {
		return nil, nil
	}
	if len(attachmentIDs) > email.DefaultLimits().MaxAttachments {
		return nil, errInvalidAttachmentSelection
	}
	seen := make(map[string]struct{}, len(attachmentIDs))
	for _, id := range attachmentIDs {
		if ids.Validate(id) != nil {
			return nil, errInvalidAttachmentSelection
		}
		if _, duplicate := seen[id]; duplicate {
			return nil, errInvalidAttachmentSelection
		}
		seen[id] = struct{}{}
	}
	var attachments []stagedEmailAttachment
	err := s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		rows, err := tx.Query(ctx, `UPDATE message_attachments SET status='sending',expires_at=now()+interval '1 hour' WHERE id=ANY($1::uuid[]) AND org_id=$2::uuid AND conversation_id=$3::uuid AND message_id IS NULL AND status='staged' AND expires_at>now() RETURNING id::text,storage_key::text,filename,content_type,size_bytes`, attachmentIDs, org, conversationID)
		if err != nil {
			return err
		}
		defer rows.Close()
		attachments = make([]stagedEmailAttachment, 0, len(attachmentIDs))
		for rows.Next() {
			var attachment stagedEmailAttachment
			if err = rows.Scan(&attachment.ID, &attachment.StorageKey, &attachment.Filename, &attachment.ContentType, &attachment.SizeBytes); err != nil {
				return err
			}
			attachments = append(attachments, attachment)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if len(attachments) != len(attachmentIDs) {
			return errInvalidAttachmentSelection
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return attachments, nil
}

func (s *Server) releaseStagedEmailAttachments(ctx context.Context, attachmentIDs []string) {
	if len(attachmentIDs) == 0 {
		return
	}
	if _, err := s.q.Exec(ctx, `UPDATE message_attachments SET status='staged',expires_at=now()+interval '24 hours' WHERE id=ANY($1::uuid[]) AND status='sending' AND message_id IS NULL`, attachmentIDs); err != nil {
		s.logError(ctx, "email reply attachments could not be released", "error", err)
	}
}

type stagedEmailAttachment struct {
	ID          string
	StorageKey  string
	Filename    string
	ContentType string
	SizeBytes   int64
}

func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request, org, conversationID string) {
	if ids.Validate(conversationID) != nil {
		writeError(w, http.StatusBadRequest, "invalid conversation id")
		return
	}
	var channel string
	if err := s.q.QueryRow(r.Context(), `SELECT channel FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid`, conversationID, org).Scan(&channel); err != nil {
		s.serverError(w, r, err)
		return
	}
	if channel != "email" {
		writeError(w, http.StatusUnprocessableEntity, "attachments are available for email replies only")
		return
	}
	limit := s.cfg.Mail.MaxAttachmentBytes
	if limit <= 0 || s.files == nil {
		writeError(w, http.StatusServiceUnavailable, "attachment storage is unavailable")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeRequestError(w, err, "upload one attachment using the file field")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	files := r.MultipartForm.File["file"]
	if len(files) != 1 || files[0].Size > limit {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("upload one file no larger than %d bytes", limit))
		return
	}
	upload, err := files[0].Open()
	if err != nil {
		writeError(w, http.StatusBadRequest, "uploaded file could not be read")
		return
	}
	defer upload.Close()
	preview := make([]byte, 512)
	previewLen, readErr := upload.Read(preview)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		s.serverError(w, r, readErr)
		return
	}
	if _, err = upload.Seek(0, io.SeekStart); err != nil {
		s.serverError(w, r, err)
		return
	}
	contentType := http.DetectContentType(preview[:previewLen])
	if parsed, _, parseErr := mime.ParseMediaType(contentType); parseErr == nil {
		contentType = parsed
	}
	id := ids.New()
	info, err := s.files.Put(r.Context(), id, upload, limit)
	if err != nil {
		if errors.Is(err, blobstore.ErrTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "attachment exceeds the configured size limit")
			return
		}
		s.serverError(w, r, err)
		return
	}
	filename := safeUploadFilename(files[0].Filename)
	_, err = s.q.Exec(r.Context(), `INSERT INTO message_attachments(id,org_id,conversation_id,storage_key,filename,content_type,size_bytes,checksum_sha256,status,uploaded_by,expires_at) VALUES($1::uuid,$2::uuid,$3::uuid,$1::uuid,$4,$5,$6,$7,'staged',$8::uuid,now()+interval '24 hours')`, id, org, conversationID, filename, contentType, info.Size, info.SHA256, principal(r).UserID)
	if err != nil {
		if cleanupErr := s.files.Delete(r.Context(), id); cleanupErr != nil {
			s.logError(r.Context(), "orphaned staged attachment cleanup failed", "attachment_id", id, "error", cleanupErr)
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, attachmentCreatedResponse{ID: id, Filename: filename, ContentType: contentType, SizeBytes: info.Size})
}

func safeUploadFilename(value string) string {
	name := filepath.Base(strings.ReplaceAll(value, "\\", "/"))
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
		name = string([]rune(name)[:255])
	}
	return name
}

func (s *Server) downloadAttachment(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid attachment id")
		return
	}
	var key, filename, contentType, status string
	var size int64
	err := s.q.QueryRow(r.Context(), `SELECT storage_key::text,filename,content_type,size_bytes,status FROM message_attachments WHERE id=$1::uuid AND org_id=$2::uuid AND message_id IS NOT NULL`, id, org).Scan(&key, &filename, &contentType, &size, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "attachment not found")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if status != "stored" || key == "" {
		writeError(w, http.StatusGone, "attachment content is unavailable")
		return
	}
	file, err := s.files.Open(r.Context(), key)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer file.Close()
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Content-Length", formatInt64(size))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	if _, err = io.Copy(w, file); err != nil {
		s.logError(r.Context(), "attachment download failed", "attachment_id", id, "error", err)
	}
}

func formatInt64(n int64) string {
	return strconv.FormatInt(n, 10)
}
