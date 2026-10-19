// Package outbound owns organization webhooks and their durable delivery outbox.
package outbound

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

const (
	EventLeadQualified       = "lead_qualified"
	EventConversationHandoff = "conversation_handoff"
	MaxAttempts              = 5
)

var ErrInvalid = errors.New("outbound: invalid input")

type Transactions interface {
	Tx(context.Context, func(context.Context, db.Querier) error) error
}

// EventWriter is the outbound port used by source domains inside their transaction.
type EventWriter interface {
	Record(context.Context, db.Querier, string, string, any) (string, error)
}

type Delivery struct {
	ID           string          `json:"id"`
	EventType    string          `json:"event_type"`
	Payload      json.RawMessage `json:"payload"`
	State        string          `json:"state"`
	RequestedAt  time.Time       `json:"requested_at"`
	ExecutedAt   *time.Time      `json:"executed_at,omitempty"`
	ConfirmedAt  *time.Time      `json:"confirmed_at,omitempty"`
	FailedAt     *time.Time      `json:"failed_at,omitempty"`
	StatusCode   *int            `json:"status_code,omitempty"`
	AttemptCount int             `json:"attempt_count"`
	DeadLetter   bool            `json:"dead_letter"`
	LastError    string          `json:"last_error,omitempty"`
}

type Endpoint struct {
	URL string `json:"url"`
}

type Repository struct {
	q      db.Querier
	tx     Transactions
	box    *secrets.Registry
	client HTTPDoer
}

type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

func NewRepository(q db.Querier, tx Transactions, box *secrets.Registry) (*Repository, error) {
	if q == nil || tx == nil {
		return nil, errors.New("outbound: database and transactions are required")
	}
	return &Repository{q: q, tx: tx, box: box, client: webhookClient()}, nil
}

// SetHTTPDoer replaces network execution while retaining endpoint validation.
// The composition root uses this boundary for deterministic delivery scenarios.
func (r *Repository) SetHTTPDoer(client HTTPDoer) { r.client = client }

func (r *Repository) Configure(ctx context.Context, org, endpoint string) (string, error) {
	endpoint = strings.TrimSpace(endpoint)
	if r.box == nil || ids.Validate(org) != nil || validateURL(ctx, endpoint) != nil {
		return "", ErrInvalid
	}
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		return "", fmt.Errorf("outbound: generate signing secret: %w", err)
	}
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	sealed, err := r.box.Seal(secret)
	if err != nil {
		return "", fmt.Errorf("outbound: encrypt signing secret: %w", err)
	}
	_, err = r.q.Exec(ctx, `INSERT INTO outbound_webhook_endpoints(org_id,url,signing_secret_ciphertext) VALUES($1::uuid,$2,$3) ON CONFLICT (org_id) DO UPDATE SET url=EXCLUDED.url,signing_secret_ciphertext=EXCLUDED.signing_secret_ciphertext,updated_at=now()`, org, endpoint, sealed)
	if err != nil {
		return "", fmt.Errorf("outbound: configure endpoint: %w", err)
	}
	return secret, nil
}

func (r *Repository) Endpoint(ctx context.Context, org string) (Endpoint, error) {
	var endpoint Endpoint
	err := r.q.QueryRow(ctx, `SELECT url FROM outbound_webhook_endpoints WHERE org_id=$1::uuid`, org).Scan(&endpoint.URL)
	if err != nil {
		return Endpoint{}, fmt.Errorf("outbound: load endpoint: %w", err)
	}
	return endpoint, nil
}

func (r *Repository) Record(ctx context.Context, tx db.Querier, org, kind string, value any) (string, error) {
	if tx == nil || ids.Validate(org) != nil || (kind != EventLeadQualified && kind != EventConversationHandoff) {
		return "", ErrInvalid
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("outbound: encode event: %w", err)
	}
	id := ids.New()
	if _, err := tx.Exec(ctx, `INSERT INTO outbound_deliveries(id,org_id,event_type,payload) VALUES($1::uuid,$2::uuid,$3,$4::jsonb)`, id, org, kind, payload); err != nil {
		return "", fmt.Errorf("outbound: record event: %w", err)
	}
	return id, nil
}

func (r *Repository) List(ctx context.Context, org string, limit, offset int) ([]Delivery, error) {
	rows, err := r.q.Query(ctx, `SELECT id::text,event_type,payload,state,requested_at,executed_at,confirmed_at,failed_at,status_code,attempt_count,last_error FROM outbound_deliveries WHERE org_id=$1::uuid ORDER BY requested_at DESC,id LIMIT $2 OFFSET $3`, org, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("outbound: list deliveries: %w", err)
	}
	defer rows.Close()
	items := []Delivery{}
	for rows.Next() {
		var d Delivery
		if err := rows.Scan(&d.ID, &d.EventType, &d.Payload, &d.State, &d.RequestedAt, &d.ExecutedAt, &d.ConfirmedAt, &d.FailedAt, &d.StatusCode, &d.AttemptCount, &d.LastError); err != nil {
			return nil, fmt.Errorf("outbound: scan delivery: %w", err)
		}
		d.DeadLetter = d.State == "failed" && d.AttemptCount == MaxAttempts
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("outbound: read deliveries: %w", err)
	}
	return items, nil
}

func (r *Repository) Replay(ctx context.Context, org, id string) error {
	if ids.Validate(org) != nil || ids.Validate(id) != nil {
		return ErrInvalid
	}
	command, err := r.q.Exec(ctx, `UPDATE outbound_deliveries SET state='requested',attempt_count=0,executed_at=NULL,confirmed_at=NULL,failed_at=NULL,status_code=NULL,last_error='',next_attempt_at=now(),updated_at=now() WHERE org_id=$1::uuid AND id=$2::uuid AND state='failed' AND attempt_count >= $3`, org, id, MaxAttempts)
	if err != nil {
		return fmt.Errorf("outbound: replay delivery: %w", err)
	}
	if command.RowsAffected() == 0 {
		return errors.New("outbound: delivery is not dead")
	}
	return nil
}

func validateURL(ctx context.Context, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return ErrInvalid
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil || len(ips) == 0 {
		return ErrInvalid
	}
	for _, item := range ips {
		if blockedIP(item.IP) {
			return ErrInvalid
		}
	}
	return nil
}

func blockedIP(ip net.IP) bool {
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}
