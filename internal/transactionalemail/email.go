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
	htmltmpl "html/template"
	"io"
	"net/mail"
	"strings"
	texttmpl "text/template"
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
	TemplatePasswordReset   = "password_reset"
	TemplateEmailVerify     = "email_verification"
	TemplateWorkspaceInvite = "workspace_invitation"
	TemplateSLAAlert        = "sla_alert"
	TemplateDailyDigest     = "daily_digest"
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
	var existingID string
	var existingHash []byte
	err = q.q.QueryRow(ctx, `SELECT id::text,payload_hash FROM transactional_email_outbox WHERE idempotency_key=$1`, key).Scan(&existingID, &existingHash)
	if err == nil {
		if !bytes.Equal(hash[:], existingHash) {
			return "", ErrIdempotencyConflict
		}
		return existingID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("transactional email: check idempotency key: %w", err)
	}
	suppressed, err := isSuppressed(ctx, q.q, address.Address)
	if err != nil {
		return "", err
	}
	if suppressed {
		return "", ErrSuppressedRecipient
	}
	id := ids.New()
	var inserted string
	err = q.q.QueryRow(ctx, `
		INSERT INTO transactional_email_outbox (id,idempotency_key,recipient,template,payload_ciphertext,payload_hash)
		VALUES ($1::uuid,$2,$3,$4,$5,$6)
		ON CONFLICT (idempotency_key) DO NOTHING RETURNING id::text`,
		id, key, address.Address, name, sealed, hash[:]).Scan(&inserted)
	if err == nil {
		return inserted, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("transactional email: enqueue: %w", err)
	}
	existingID = ""
	existingHash = nil
	err = q.q.QueryRow(ctx, `SELECT id::text,payload_hash FROM transactional_email_outbox WHERE idempotency_key=$1`, key).Scan(&existingID, &existingHash)
	if err != nil {
		return "", fmt.Errorf("transactional email: read idempotency record: %w", err)
	}
	if !bytes.Equal(hash[:], existingHash) {
		return "", ErrIdempotencyConflict
	}
	return existingID, nil
}

var ErrSuppressedRecipient = errors.New("transactional email: recipient is suppressed after a bounce or complaint")

func isSuppressed(ctx context.Context, q db.Querier, recipient string) (bool, error) {
	var suppressed bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM transactional_email_suppressions WHERE recipient=$1)`, strings.ToLower(strings.TrimSpace(recipient))).Scan(&suppressed)
	if err != nil {
		return false, fmt.Errorf("transactional email: check recipient suppression: %w", err)
	}
	return suppressed, nil
}

func validData(name string, data Data) bool {
	switch name {
	case TemplatePasswordReset, TemplateEmailVerify:
		return strings.TrimSpace(data["url"]) != ""
	case TemplateWorkspaceInvite:
		return strings.TrimSpace(data["url"]) != "" && strings.TrimSpace(data["workspace"]) != "" && strings.TrimSpace(data["role"]) != ""
	case TemplateSLAAlert:
		return strings.TrimSpace(data["conversation"]) != "" && strings.TrimSpace(data["workspace"]) != ""
	case TemplateDailyDigest:
		return strings.TrimSpace(data["workspace"]) != "" && strings.TrimSpace(data["summary"]) != ""
	default:
		return false
	}
}

type templateDef struct{ subject, text, html string }

var templates = map[string]templateDef{
	TemplatePasswordReset:   {"Reset your Inquiry password", "Use this link to reset your password: {{.url}}\nIf you did not request this, ignore this message.", `<p>Use this link to reset your password:</p><p><a href="{{.url}}">Reset password</a></p><p>If you did not request this, ignore this message.</p>`},
	TemplateEmailVerify:     {"Verify your Inquiry email", "Verify your email address: {{.url}}", `<p>Verify your email address:</p><p><a href="{{.url}}">Verify email</a></p>`},
	TemplateWorkspaceInvite: {"You're invited to {{.workspace}} on Inquiry", "You have been invited to {{.workspace}} as {{.role}}. Join here: {{.url}}", `<p>You have been invited to <strong>{{.workspace}}</strong> as {{.role}}.</p><p><a href="{{.url}}">Join workspace</a></p>`},
	TemplateSLAAlert:        {"A conversation needs attention", "{{.conversation}} in {{.workspace}} has passed its response target.", `<p><strong>{{.conversation}}</strong> in {{.workspace}} has passed its response target.</p>`},
	TemplateDailyDigest:     {"Your Inquiry daily digest for {{.workspace}}", "{{.summary}}", `<p>{{.summary}}</p>`},
}

func Render(id, recipient, name string, data Data) (Rendered, error) {
	t, ok := templates[name]
	if !ok || !validAddress(recipient) || !validData(name, data) {
		return Rendered{}, ErrInvalidEmail
	}
	var out Rendered
	out.ID = id
	out.To = recipient
	for _, part := range []struct {
		source string
		dst    *string
		html   bool
	}{
		{t.subject, &out.Subject, false}, {t.text, &out.Text, false}, {t.html, &out.HTML, true},
	} {
		var parsed interface{ Execute(io.Writer, any) error }
		var err error
		if part.html {
			parsed, err = htmltmpl.New(name).Parse(part.source)
		} else {
			parsed, err = texttmpl.New(name).Parse(part.source)
		}
		if err != nil {
			return Rendered{}, fmt.Errorf("transactional email: parse template: %w", err)
		}
		var b bytes.Buffer
		if err := parsed.Execute(&b, data); err != nil {
			return Rendered{}, fmt.Errorf("transactional email: render template: %w", err)
		}
		value := b.String()
		if part.dst == &out.Subject {
			value = strings.NewReplacer("\r", " ", "\n", " ").Replace(value)
		}
		*part.dst = value
	}
	return out, nil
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

type item struct {
	id, to, template, sealed, leaseToken string
	attempts                             int
}

// Process sends up to limit due rows. Claims use SKIP LOCKED and expiring leases
// so multiple worker replicas can drain the outbox without taking each other's rows.
func (o *Outbox) Process(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 500 {
		return 0, ErrInvalidEmail
	}
	rows, err := o.q.Query(ctx, `WITH due AS (
		SELECT id FROM transactional_email_outbox
		WHERE ((status='pending' AND next_attempt_at <= $1) OR (status='processing' AND lease_until <= $1)) AND attempts < $2
		ORDER BY next_attempt_at,created_at FOR UPDATE SKIP LOCKED LIMIT $3
	) UPDATE transactional_email_outbox o SET status='processing',attempts=o.attempts+1,lease_until=$1+($4 * interval '1 microsecond'),lease_token=gen_random_uuid(),updated_at=$1
	FROM due WHERE o.id=due.id RETURNING o.id::text,o.recipient,o.template,o.payload_ciphertext,o.attempts,o.lease_token::text`, o.clk.Now(), o.maxAttempts, limit, o.lease.Microseconds())
	if err != nil {
		return 0, fmt.Errorf("transactional email: claim outbox: %w", err)
	}
	var batch []item
	for rows.Next() {
		var v item
		if err := rows.Scan(&v.id, &v.to, &v.template, &v.sealed, &v.attempts, &v.leaseToken); err != nil {
			rows.Close()
			return 0, err
		}
		batch = append(batch, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if _, err := o.q.Exec(ctx, `UPDATE transactional_email_outbox SET status='dead',lease_until=NULL,lease_token=NULL,last_error=COALESCE(last_error,'maximum delivery attempts reached'),updated_at=$1 WHERE attempts >= $2 AND ((status='pending' AND next_attempt_at <= $1) OR (status='processing' AND lease_until <= $1))`, o.clk.Now(), o.maxAttempts); err != nil {
		return 0, fmt.Errorf("transactional email: dead-letter exhausted rows: %w", err)
	}
	processed := 0
	for _, v := range batch {
		if err := ctx.Err(); err != nil {
			return processed, err
		}
		suppressed, err := isSuppressed(ctx, o.q, v.to)
		if err != nil {
			return processed, err
		}
		if suppressed {
			cmd, err := o.q.Exec(ctx, `UPDATE transactional_email_outbox SET status='dead',lease_until=NULL,lease_token=NULL,last_error='recipient suppressed after bounce or complaint',updated_at=$3 WHERE id=$1::uuid AND status='processing' AND lease_token=$2::uuid`, v.id, v.leaseToken, o.clk.Now())
			if err != nil {
				return processed, fmt.Errorf("transactional email: suppress delivery: %w", err)
			}
			if cmd.RowsAffected() != 1 {
				return processed, fmt.Errorf("transactional email: outbox lease was lost before suppression")
			}
			processed++
			continue
		}
		plain, err := o.box.Open(v.sealed)
		var data Data
		if err == nil {
			err = json.Unmarshal([]byte(plain), &data)
		}
		var rendered Rendered
		if err == nil {
			rendered, err = Render(v.id, v.to, v.template, data)
		}
		var messageID string
		if err == nil {
			messageID, err = o.sender.Send(ctx, rendered)
		}
		now := o.clk.Now()
		if err == nil {
			cmd, updateErr := o.q.Exec(ctx, `UPDATE transactional_email_outbox SET status='sent',lease_until=NULL,lease_token=NULL,provider_message_id=NULLIF($2,''),last_error=NULL,sent_at=$3,updated_at=$3 WHERE id=$1::uuid AND status='processing' AND lease_token=$4::uuid`, v.id, messageID, now, v.leaseToken)
			err = updateErr
			if err == nil && cmd.RowsAffected() != 1 {
				err = fmt.Errorf("outbox lease was lost before marking sent")
			}
		} else {
			delay := o.retryBase * time.Duration(1<<min(v.attempts-1, 10))
			status := "pending"
			var sentAt any
			if v.attempts >= o.maxAttempts {
				status = "dead"
			}
			cmd, updateErr := o.q.Exec(ctx, `UPDATE transactional_email_outbox SET status=$2,lease_until=NULL,lease_token=NULL,next_attempt_at=$3,last_error=$4,sent_at=$5,updated_at=$6 WHERE id=$1::uuid AND status='processing' AND lease_token=$7::uuid`, v.id, status, now.Add(delay), secrets.Redact(err.Error()), sentAt, now, v.leaseToken)
			err = updateErr
			if err == nil && cmd.RowsAffected() != 1 {
				err = fmt.Errorf("outbox lease was lost before recording failure")
			}
		}
		if err != nil {
			return processed, fmt.Errorf("transactional email: finish outbox item %s: %w", v.id, err)
		}
		processed++
	}
	return processed, nil
}
