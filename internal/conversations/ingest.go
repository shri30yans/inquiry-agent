package conversations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

// Ingest writes one inbound provider message and applies the shared contact,
// conversation lifecycle and escalation rules in the caller's transaction.
type Ingest struct {
	q                 db.Querier
	files             blobstore.Store
	maxAttachmentSize int64
	log               *observability.Logger
}

// NewIngest constructs the shared ingestion use case.
func NewIngest(files blobstore.Store, maxAttachmentSize int64, log *observability.Logger) *Ingest {
	return &Ingest{files: files, maxAttachmentSize: maxAttachmentSize, log: log}
}

// Within binds this use case to the transaction that owns the inbound event.
func (i *Ingest) Within(tx db.Querier) (*Ingest, error) {
	if tx == nil {
		return nil, errors.New("conversations: ingest needs a transaction")
	}
	return &Ingest{q: tx, files: i.files, maxAttachmentSize: i.maxAttachmentSize, log: i.log}, nil
}

// Ingest applies the inbound use case within the transaction supplied by the caller.
func (i *Ingest) Ingest(ctx context.Context, tx db.Querier, input IngestInput) (IngestResult, error) {
	within, err := i.Within(tx)
	if err != nil {
		return IngestResult{}, err
	}
	return within.Run(ctx, input)
}

// LinkContact associates an anonymous or provider identity with a conversation.
func (i *Ingest) LinkContact(ctx context.Context, tx db.Querier, orgID, conversationID string, contact ContactIdentifier) error {
	if tx == nil {
		return errors.New("conversations: contact linking needs a transaction")
	}
	return linkContact(ctx, tx, orgID, conversationID, contact)
}

type InboundAttachment struct {
	Filename, ContentType string
	Size                  int64
	Content               io.Reader
	Inline                bool
}

// IngestInput contains provider-neutral message data. ThreadID and ConversationID
// are optional; providers that identify an existing conversation supply one.
type IngestInput struct {
	OrganizationID, AccountID, Channel  string
	ProviderMessageID, ProviderThreadID string
	InternetMessageID, InReplyTo        string
	References                          []string
	ConversationID                      string
	Contact                             *ContactIdentifier
	FromAddress, FromName               string
	To, Cc                              []string
	Subject, Body, HTMLBody             string
	Headers                             json.RawMessage
	BodyTruncated                       bool
	TruncatedAt                         int
	ReceivedAt                          time.Time
	SentAt                              time.Time
	Attachments                         []InboundAttachment
}

type IngestResult struct {
	ConversationID, MessageID string
	Duplicate                 bool
	StoredAttachmentKeys      []string
}

func (i *Ingest) Run(ctx context.Context, in IngestInput) (IngestResult, error) {
	if in.OrganizationID == "" || in.AccountID == "" || in.Channel == "" || (in.Channel != "website" && in.ProviderMessageID == "") || in.ReceivedAt.IsZero() {
		return IngestResult{}, errors.New("conversations: incomplete inbound message identity")
	}
	conversationID := in.ConversationID
	repo := ingestRepository{q: i.q}
	if in.SentAt.IsZero() {
		in.SentAt = in.ReceivedAt
	}
	conversationAt := in.ReceivedAt
	if in.Channel == "email" {
		conversationAt = in.SentAt
	}
	if conversationID == "" {
		thread := in.ProviderThreadID
		if in.Channel == "email" && thread == "" {
			refs := append([]string(nil), in.References...)
			if in.InReplyTo != "" {
				refs = append(refs, in.InReplyTo)
			}
			if len(refs) > 0 {
				existing, found, err := repo.findEmailThread(ctx, in.AccountID, in.OrganizationID, refs)
				if err != nil {
					return IngestResult{}, err
				}
				if found {
					thread = existing
				}
			}
		}
		if thread == "" && len(in.References) > 0 {
			thread = in.References[0]
		}
		if thread == "" {
			thread = in.InReplyTo
		}
		if thread == "" {
			thread = in.InternetMessageID
		}
		if thread == "" {
			thread = in.ProviderMessageID
		}
		var err error
		if conversationID, err = repo.createInboundConversation(ctx, in, thread, conversationAt); err != nil {
			return IngestResult{}, fmt.Errorf("conversations: create inbound conversation: %w", err)
		}
	}
	headers := in.Headers
	if len(headers) == 0 {
		headers = json.RawMessage(`{}`)
	}
	messageID, inserted, err := repo.insertInboundMessage(ctx, in, conversationID, headers)
	if err != nil {
		return IngestResult{}, fmt.Errorf("conversations: record inbound message: %w", err)
	}
	if !inserted {
		return IngestResult{ConversationID: conversationID, Duplicate: true}, nil
	}
	live := true
	if in.Channel == "email" {
		if live, err = repo.isLiveInbound(ctx, messageID, in.OrganizationID); err != nil {
			return IngestResult{}, err
		}
	}
	if live {
		if err = reopenConversationForInbound(ctx, i.q, in.OrganizationID, conversationID); err != nil {
			return IngestResult{}, err
		}
	} else if in.Channel == "email" {
		if err = repo.resolveEmptyConversation(ctx, conversationID, in.OrganizationID, conversationAt); err != nil {
			return IngestResult{}, err
		}
	}
	unread := live
	if err = repo.updateInboundCounts(ctx, conversationID, conversationAt, unread, in.OrganizationID); err != nil {
		return IngestResult{}, err
	}
	stored, err := i.storeAttachments(ctx, in.OrganizationID, conversationID, messageID, in.Attachments)
	result := IngestResult{ConversationID: conversationID, MessageID: messageID, StoredAttachmentKeys: stored}
	if err != nil {
		return result, err
	}
	if in.Contact != nil {
		if err = linkContact(ctx, i.q, in.OrganizationID, conversationID, *in.Contact); err != nil {
			return result, err
		}
	}
	searchable := in.Subject + "\n" + in.Body
	if err = handling.ApplyEscalationRules(ctx, i.q, in.OrganizationID, conversationID, messageID, searchable); err != nil {
		return result, err
	}
	return result, nil
}

func (i *Ingest) storeAttachments(ctx context.Context, org, conversation, message string, attachments []InboundAttachment) ([]string, error) {
	keys := make([]string, 0, len(attachments))
	limit := i.maxAttachmentSize
	for _, a := range attachments {
		id := uuid.NewString()
		filename := safeFilename(a.Filename)
		contentType := safeContentType(a.ContentType)
		status, detail := "failed", "Attachment content could not be stored."
		key, checksum := "", ""
		size := a.Size
		if size < 0 {
			size = 0
		}
		if size > limit {
			status, detail = "too_large", "Attachment exceeds the configured size limit."
		} else if a.Content != nil && i.files != nil {
			info, e := i.files.Put(ctx, id, a.Content, limit)
			if errors.Is(e, blobstore.ErrTooLarge) {
				status, detail = "too_large", "Attachment exceeds the configured size limit."
			} else if e == nil {
				status, detail, size = "stored", "", info.Size
				key, checksum = id, info.SHA256
				keys = append(keys, id)
			} else if i.log != nil {
				i.log.ErrorContext(ctx, "inbound email attachment storage failed", "org_id", org, "message_id", message, "error", e)
			}
		} else if a.Content != nil && i.files == nil {
			detail = "Attachment storage is not configured."
		}
		if e := (ingestRepository{q: i.q}).insertAttachment(ctx, id, org, conversation, message, key, filename, contentType, size, checksum, a.Inline, status, detail); e != nil {
			return keys, e
		}
	}
	return keys, nil
}

func safeFilename(name string) string {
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
		name = string([]rune(name)[:255])
	}
	return name
}
func safeContentType(value string) string {
	parsed, _, err := mime.ParseMediaType(strings.TrimSpace(value))
	if err != nil || parsed == "" {
		return "application/octet-stream"
	}
	return parsed
}
