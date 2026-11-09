// Package transactionalemail owns product email templates, encrypted delivery
// intent, and retryable provider delivery. It is separate from mailbox email,
// which syncs customer conversations.
package transactionalemail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

var (
	ErrInvalidEmail        = errors.New("transactional email: invalid message")
	ErrIdempotencyConflict = errors.New("transactional email: idempotency key reused for a different message")
)

const (
	TemplatePasswordReset       = "password_reset"
	TemplateEmailVerify         = "email_verification"
	TemplateWorkspaceInvite     = "workspace_invitation"
	TemplateSLAAlert            = "sla_alert"
	TemplateDailyDigest         = "daily_digest"
	TemplateWebsiteConversation = "website_conversation"
	TemplateWebsiteReply        = "website_reply"
)

type Data map[string]string

type Rendered struct {
	ID      string
	To      string
	Subject string
	Text    string
	HTML    string
}

type Sender interface {
	Send(context.Context, Rendered) (string, error)
}

type Queue struct {
	q   db.Querier
	box *secrets.Registry
}

func NewQueue(q db.Querier, box *secrets.Registry) (*Queue, error) {
	if q == nil || box == nil {
		return nil, fmt.Errorf("transactional email: database and encryption are required: %w", ErrInvalidEmail)
	}
	return &Queue{q: q, box: box}, nil
}

// Enqueue stores a deduplicated, encrypted message intent. Reusing a key with
// different content is an error instead of silently changing the recipient.
func (q *Queue) Enqueue(ctx context.Context, key, recipient, name string, data Data) (string, error) {
	return q.EnqueueUsing(ctx, q.q, key, recipient, name, data)
}

// EnqueueUsing writes through a caller's transaction so a domain can commit
// its opt-in or reply publication atomically with the encrypted email intent.
func (q *Queue) EnqueueUsing(ctx context.Context, store db.Querier, key, recipient, name string, data Data) (string, error) {
	key = strings.TrimSpace(key)
	address, err := mail.ParseAddress(strings.TrimSpace(recipient))
	if err != nil || address.Address != strings.TrimSpace(recipient) || len(address.Address) > 320 || len(key) == 0 || len(key) > 256 || !validData(name, data) {
		return "", ErrInvalidEmail
	}
	plain, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("transactional email: encode template data: %w", err)
	}
	if len(plain) > 64<<10 {
		return "", ErrInvalidEmail
	}
	sealed, err := q.box.Seal(string(plain))
	if err != nil {
		return "", fmt.Errorf("transactional email: encrypt template data: %w", err)
	}
	hashInput := append([]byte(name+"\x00"+address.Address+"\x00"), plain...)
	hash := sha256.Sum256(hashInput)
	repository := outboxRepository{q: q.q}
	existing, err := repository.findByKey(ctx, store, key)
	if err == nil {
		if !bytes.Equal(hash[:], existing.Hash) {
			return "", ErrIdempotencyConflict
		}
		return existing.ID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("transactional email: check idempotency key: %w", err)
	}
	suppressed, err := repository.suppressed(ctx, store, strings.ToLower(strings.TrimSpace(address.Address)))
	if err != nil {
		return "", err
	}
	if suppressed {
		return "", ErrSuppressedRecipient
	}
	id := ids.New()
	inserted, err := repository.insert(ctx, store, enqueueRecord{ID: id, Key: key, Recipient: address.Address, Template: name, Ciphertext: sealed, Hash: hash[:]})
	if err == nil {
		return inserted, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("transactional email: enqueue: %w", err)
	}
	existing, err = repository.findByKey(ctx, store, key)
	if err != nil {
		return "", fmt.Errorf("transactional email: read idempotency record: %w", err)
	}
	if !bytes.Equal(hash[:], existing.Hash) {
		return "", ErrIdempotencyConflict
	}
	return existing.ID, nil
}

// Status returns the delivery state for an idempotent product email intent.
func (q *Queue) Status(ctx context.Context, key string) (string, bool, error) {
	status, err := (outboxRepository{q: q.q}).status(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("transactional email: read outbox status: %w", err)
	}
	return status, true, nil
}

func (q *Queue) EnqueueWebsiteConversation(ctx context.Context, store db.Querier, key, recipient, site, transcript string) (string, error) {
	return q.EnqueueUsing(ctx, store, key, recipient, TemplateWebsiteConversation, Data{"site": site, "transcript": transcript})
}

func (q *Queue) EnqueueWebsiteReply(ctx context.Context, store db.Querier, key, recipient, reply string) (string, error) {
	id, err := q.EnqueueUsing(ctx, store, key, recipient, TemplateWebsiteReply, Data{"reply": reply})
	if errors.Is(err, ErrSuppressedRecipient) {
		return "", nil
	}
	return id, err
}

func (q *Queue) WebsiteEmailStatus(ctx context.Context, key string) (string, bool, error) {
	return q.Status(ctx, key)
}

var ErrSuppressedRecipient = errors.New("transactional email: recipient is suppressed after a bounce or complaint")

func isSuppressed(ctx context.Context, q db.Querier, recipient string) (bool, error) {
	suppressed, err := (outboxRepository{q: q}).suppressed(ctx, q, strings.ToLower(strings.TrimSpace(recipient)))
	if err != nil {
		return false, fmt.Errorf("transactional email: check recipient suppression: %w", err)
	}
	return suppressed, nil
}

type Outbox struct {
	q           db.Querier
	box         *secrets.Registry
	sender      Sender
	clk         clock.Clock
	maxAttempts int
	lease       time.Duration
	retryBase   time.Duration
}

func NewOutbox(q db.Querier, box *secrets.Registry, sender Sender, clk clock.Clock, maxAttempts int, lease, retryBase time.Duration) (*Outbox, error) {
	if q == nil || box == nil || sender == nil || clk == nil || maxAttempts < 1 || lease <= 0 || retryBase <= 0 {
		return nil, fmt.Errorf("transactional email: invalid outbox dependencies: %w", ErrInvalidEmail)
	}
	return &Outbox{q: q, box: box, sender: sender, clk: clk, maxAttempts: maxAttempts, lease: lease, retryBase: retryBase}, nil
}

// Process sends up to limit due rows. Claims use SKIP LOCKED and expiring leases
// so multiple worker replicas can drain the outbox without taking each other's rows.
func (o *Outbox) Process(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 500 {
		return 0, ErrInvalidEmail
	}
	repository := outboxRepository{q: o.q}
	batch, err := repository.claim(ctx, o.clk.Now(), o.maxAttempts, limit, o.lease)
	if err != nil {
		return 0, fmt.Errorf("transactional email: claim outbox: %w", err)
	}
	if err := repository.deadLetterExhausted(ctx, o.clk.Now(), o.maxAttempts); err != nil {
		return 0, fmt.Errorf("transactional email: dead-letter exhausted rows: %w", err)
	}
	processed := 0
	for _, v := range batch {
		if err := ctx.Err(); err != nil {
			return processed, err
		}
		suppressed, err := isSuppressed(ctx, o.q, v.Recipient)
		if err != nil {
			return processed, err
		}
		if suppressed {
			affected, err := repository.suppressLease(ctx, outboxLease{ID: v.ID, Token: v.LeaseToken, At: o.clk.Now()})
			if err != nil {
				return processed, fmt.Errorf("transactional email: suppress delivery: %w", err)
			}
			if affected != 1 {
				return processed, fmt.Errorf("transactional email: outbox lease was lost before suppression")
			}
			processed++
			continue
		}
		plain, err := o.box.Open(v.Ciphertext)
		var data Data
		if err == nil {
			err = json.Unmarshal([]byte(plain), &data)
		}
		var rendered Rendered
		if err == nil {
			rendered, err = Render(v.ID, v.Recipient, v.Template, data)
		}
		var messageID string
		if err == nil {
			messageID, err = o.sender.Send(ctx, rendered)
		}
		now := o.clk.Now()
		if err == nil {
			affected, updateErr := repository.markSent(ctx, outboxSendResult{Lease: outboxLease{ID: v.ID, Token: v.LeaseToken, At: now}, MessageID: messageID}, now)
			err = updateErr
			if err == nil && affected != 1 {
				err = fmt.Errorf("outbox lease was lost before marking sent")
			}
		} else {
			delay := o.retryBase * time.Duration(1<<min(v.Attempts-1, 10))
			status := "pending"
			var sentAt any
			if v.Attempts >= o.maxAttempts {
				status = "dead"
			}
			affected, updateErr := repository.markFailed(ctx, outboxFailure{Lease: outboxLease{ID: v.ID, Token: v.LeaseToken, At: now}, Status: status, NextAttempt: now.Add(delay), Detail: secrets.Redact(err.Error()), SentAt: sentAt})
			err = updateErr
			if err == nil && affected != 1 {
				err = fmt.Errorf("outbox lease was lost before recording failure")
			}
		}
		if err != nil {
			return processed, fmt.Errorf("transactional email: finish outbox item %s: %w", v.ID, err)
		}
		processed++
	}
	return processed, nil
}
