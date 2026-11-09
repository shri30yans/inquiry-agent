package delivery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

var (
	ErrAttachmentConversation = errors.New("delivery: attachments are available for email conversations only")
	ErrAttachmentUnavailable  = errors.New("delivery: attachment content is unavailable")
)

type AttachmentTransactions interface {
	Tx(context.Context, func(context.Context, db.Querier) error) error
}

type Attachment struct {
	ID          string `json:"id"`
	StorageKey  string `json:"-"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Status      string `json:"-"`
}

type AttachmentService struct {
	q     db.Querier
	tx    AttachmentTransactions
	files blobstore.Store
	log   *observability.Logger
}

func NewAttachmentService(q db.Querier, tx AttachmentTransactions, files blobstore.Store, log *observability.Logger) (*AttachmentService, error) {
	if q == nil || tx == nil || files == nil {
		return nil, errors.New("delivery: attachment service requires database, transactions and storage")
	}
	return &AttachmentService{q: q, tx: tx, files: files, log: log}, nil
}

func (s *AttachmentService) Stage(ctx context.Context, orgID, conversationID, uploadedBy, filename, contentType string, source io.Reader, limit int64) (Attachment, error) {
	channel, err := (attachmentRepository{}).conversationChannel(ctx, s.q, conversationID, orgID)
	if err != nil {
		return Attachment{}, err
	}
	if channel != "email" {
		return Attachment{}, ErrAttachmentConversation
	}
	if limit <= 0 {
		return Attachment{}, errors.New("delivery: attachment size limit must be positive")
	}
	id := ids.New()
	info, err := s.files.Put(ctx, id, source, limit)
	if err != nil {
		return Attachment{}, err
	}
	attachment := Attachment{ID: id, StorageKey: id, Filename: SafeAttachmentFilename(filename), ContentType: contentType, SizeBytes: info.Size, Status: "staged"}
	err = (attachmentRepository{}).insert(ctx, s.q, attachment, orgID, conversationID, uploadedBy, info.SHA256)
	if err != nil {
		if cleanupErr := s.files.Delete(ctx, id); cleanupErr != nil {
			return Attachment{}, errors.Join(err, fmt.Errorf("remove unrecorded attachment: %w", cleanupErr))
		}
		return Attachment{}, err
	}
	return attachment, nil
}

func (s *AttachmentService) Reserve(ctx context.Context, orgID, conversationID string, attachmentIDs []string, max int) ([]Attachment, error) {
	if len(attachmentIDs) == 0 {
		return nil, nil
	}
	if max < 1 || len(attachmentIDs) > max {
		return nil, ErrInvalidAttachmentSelection
	}
	seen := make(map[string]struct{}, len(attachmentIDs))
	for _, id := range attachmentIDs {
		if ids.Validate(id) != nil {
			return nil, ErrInvalidAttachmentSelection
		}
		if _, ok := seen[id]; ok {
			return nil, ErrInvalidAttachmentSelection
		}
		seen[id] = struct{}{}
	}
	var out []Attachment
	err := s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var err error
		out, err = (attachmentRepository{}).reserve(ctx, tx, attachmentIDs, orgID, conversationID)
		if err != nil {
			return err
		}
		if len(out) != len(attachmentIDs) {
			return ErrInvalidAttachmentSelection
		}
		return nil
	})
	return out, err
}

func (s *AttachmentService) Release(ctx context.Context, attachmentIDs []string) error {
	if len(attachmentIDs) == 0 {
		return nil
	}
	return (attachmentRepository{}).release(ctx, s.q, attachmentIDs)
}

func (s *AttachmentService) Download(ctx context.Context, orgID, id string) (Attachment, io.ReadCloser, error) {
	item, err := (attachmentRepository{}).download(ctx, s.q, id, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Attachment{}, nil, pgx.ErrNoRows
	}
	if err != nil {
		return Attachment{}, nil, err
	}
	if item.Status != "stored" || item.StorageKey == "" {
		return item, nil, ErrAttachmentUnavailable
	}
	file, err := s.files.Open(ctx, item.StorageKey)
	if err != nil {
		return Attachment{}, nil, err
	}
	return item, file, nil
}

func (s *AttachmentService) ExpireStaged(ctx context.Context, limit int) (int, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	idsToDelete, err := (attachmentRepository{}).expired(ctx, s.q, limit)
	if err != nil {
		return 0, err
	}
	expired := 0
	for _, id := range idsToDelete {
		var key string
		err = s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
			var deleteErr error
			key, deleteErr = (attachmentRepository{}).deleteExpired(ctx, tx, id)
			return deleteErr
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return expired, err
		}
		if err = s.files.Delete(ctx, key); err != nil {
			if s.log != nil {
				s.log.ErrorContext(ctx, "expired staged attachment could not be removed from storage", "attachment_id", id, "error", err)
			}
			continue
		}
		expired++
	}
	return expired, nil
}

func SafeAttachmentFilename(value string) string {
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
