package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

var errInvalidAttachmentSelection = delivery.ErrInvalidAttachmentSelection

func (s *Server) loadStagedEmailAttachments(ctx context.Context, org, conversationID string, attachmentIDs []string) ([]delivery.Attachment, error) {
	return s.attachments.Reserve(ctx, org, conversationID, attachmentIDs, email.DefaultLimits().MaxAttachments)
}

func (s *Server) releaseStagedEmailAttachments(ctx context.Context, attachmentIDs []string) {
	if err := s.attachments.Release(ctx, attachmentIDs); err != nil {
		s.logError(ctx, "email reply attachments could not be released", "error", err)
	}
}

func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request, org, conversationID string) {
	if ids.Validate(conversationID) != nil {
		writeError(w, http.StatusBadRequest, "invalid conversation id")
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
	item, err := s.attachments.Stage(r.Context(), org, conversationID, principal(r).UserID, files[0].Filename, contentType, upload, limit)
	if errors.Is(err, delivery.ErrAttachmentConversation) {
		writeError(w, http.StatusUnprocessableEntity, "attachments are available for email replies only")
		return
	}
	if errors.Is(err, blobstore.ErrTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "attachment exceeds the configured size limit")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, attachmentCreatedResponse{ID: item.ID, Filename: item.Filename, ContentType: item.ContentType, SizeBytes: item.SizeBytes})
}

func (s *Server) downloadAttachment(w http.ResponseWriter, r *http.Request, org, id string) {
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid attachment id")
		return
	}
	item, file, err := s.attachments.Download(r.Context(), org, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "attachment not found")
		return
	}
	if errors.Is(err, delivery.ErrAttachmentUnavailable) {
		writeError(w, http.StatusGone, "attachment content is unavailable")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer file.Close()
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": item.Filename})
	w.Header().Set("Content-Type", item.ContentType)
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Content-Length", strconv.FormatInt(item.SizeBytes, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	if _, err = io.Copy(w, file); err != nil {
		s.logError(r.Context(), "attachment download failed", "attachment_id", id, "error", err)
	}
}
