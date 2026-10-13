//go:build integration

package transactionalemail

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

type flakySender struct {
	calls int
	fail  int
	got   []Rendered
}

func (f *flakySender) Send(_ context.Context, m Rendered) (string, error) {
	f.calls++
	f.got = append(f.got, m)
	if f.calls <= f.fail {
		return "", errors.New("temporary provider failure")
	}
	return "provider-id", nil
}

func clearTestOutbox(t *testing.T, f *dbtest.Fixture) {
	t.Helper()
	if _, err := f.Pool.Exec(context.Background(), `DELETE FROM transactional_email_outbox`); err != nil {
		t.Fatalf("clear outbox fixture: %v", err)
	}
}

func TestIntegrationOutboxIdempotencyRetriesAndEncryption(t *testing.T) {
	f := dbtest.New(t)
	clearTestOutbox(t, f)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond).Add(time.Second)
	clk := clock.NewFake(now)
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	queue, err := NewQueue(f.DB.Querier(), box)
	if err != nil {
		t.Fatal(err)
	}
	data := Data{"url": "https://example.com/reset?token=secret-token-value"}
	key := "password-reset:user-1:" + ids.New()
	id, err := queue.Enqueue(ctx, key, "person@example.com", TemplatePasswordReset, data)
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	duplicate, err := queue.Enqueue(ctx, key, "person@example.com", TemplatePasswordReset, data)
	if err != nil || duplicate != id {
		t.Fatalf("duplicate Enqueue id=%q err=%v", duplicate, err)
	}
	if _, err := queue.Enqueue(ctx, key, "other@example.com", TemplatePasswordReset, data); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflicting Enqueue err=%v", err)
	}
	var ciphertext string
	if err := f.Pool.QueryRow(ctx, `SELECT payload_ciphertext FROM transactional_email_outbox WHERE id=$1::uuid`, id).Scan(&ciphertext); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ciphertext, secrets.Prefix) || strings.Contains(ciphertext, "secret-token-value") {
		t.Fatalf("payload was not encrypted: %q", ciphertext)
	}

	sender := &flakySender{fail: 1}
	outbox, err := NewOutbox(f.DB.Querier(), box, sender, clk, 3, 3*time.Minute, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	count, err := outbox.Process(ctx, 10)
	if err != nil || count != 1 {
		t.Fatalf("first Process count=%d err=%v", count, err)
	}
	var status string
	var attempts int
	var next time.Time
	if err := f.Pool.QueryRow(ctx, `SELECT status,attempts,next_attempt_at FROM transactional_email_outbox WHERE id=$1::uuid`, id).Scan(&status, &attempts, &next); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || attempts != 1 || !next.Equal(now.Add(time.Minute)) {
		t.Fatalf("after failure status=%s attempts=%d next=%s", status, attempts, next)
	}
	clk.Advance(time.Minute)
	count, err = outbox.Process(ctx, 10)
	if err != nil || count != 1 {
		t.Fatalf("retry Process count=%d err=%v", count, err)
	}
	if err := f.Pool.QueryRow(ctx, `SELECT status,attempts FROM transactional_email_outbox WHERE id=$1::uuid`, id).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "sent" || attempts != 2 {
		t.Fatalf("after success status=%s attempts=%d", status, attempts)
	}
	if sender.calls != 2 || !strings.Contains(sender.got[0].Text, "secret-token-value") {
		t.Fatalf("sender calls/content = %d, %+v", sender.calls, sender.got)
	}
}

func TestIntegrationOutboxDeadLettersAtAttemptLimit(t *testing.T) {
	f := dbtest.New(t)
	clearTestOutbox(t, f)
	ctx := context.Background()
	clk := clock.NewFake(time.Now().UTC().Truncate(time.Microsecond).Add(time.Second))
	box, _ := secrets.NewRegistry(make([]byte, 32))
	queue, _ := NewQueue(f.DB.Querier(), box)
	key := "invite:" + ids.New()
	if _, err := queue.Enqueue(ctx, key, "person@example.com", TemplateWorkspaceInvite, Data{"url": "https://example.com/join", "workspace": "Workspace", "role": "agent"}); err != nil {
		t.Fatal(err)
	}
	sender := &flakySender{fail: 5}
	outbox, _ := NewOutbox(f.DB.Querier(), box, sender, clk, 2, 3*time.Minute, time.Second)
	if _, err := outbox.Process(ctx, 5); err != nil {
		t.Fatal(err)
	}
	clk.Advance(time.Second)
	if _, err := outbox.Process(ctx, 5); err != nil {
		t.Fatal(err)
	}
	var status string
	var attempts int
	if err := f.Pool.QueryRow(ctx, `SELECT status,attempts FROM transactional_email_outbox WHERE idempotency_key=$1`, key).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "dead" || attempts != 2 {
		t.Fatalf("dead letter status=%s attempts=%d", status, attempts)
	}
}

func TestIntegrationBounceEventIsIdempotentAndSuppressesFutureMail(t *testing.T) {
	f := dbtest.New(t)
	clearTestOutbox(t, f)
	h := &SNSWebhook{database: f.DB, region: "eu-west-1", topicARN: "arn:aws:sns:eu-west-1:123456789012:email-events"}
	box, _ := secrets.NewRegistry(make([]byte, 32))
	queue, _ := NewQueue(f.DB.Querier(), box)
	recipient := strings.ToLower(ids.New()) + "@example.com"
	queuedID, err := queue.Enqueue(context.Background(), "before-bounce:"+ids.New(), recipient, TemplatePasswordReset, Data{"url": "https://example.com/reset"})
	if err != nil {
		t.Fatal(err)
	}
	e := snsEnvelope{Type: "Notification", MessageID: "ses-event:" + ids.New(), TopicARN: h.topicARN, Message: fmt.Sprintf(`{"eventType":"Bounce","bounce":{"bounceType":"Permanent","bouncedRecipients":[{"emailAddress":%q}]}}`, strings.ToUpper(recipient))}
	if err := h.recordNotification(context.Background(), e); err != nil {
		t.Fatalf("recordNotification: %v", err)
	}
	if err := h.recordNotification(context.Background(), e); err != nil {
		t.Fatalf("duplicate recordNotification: %v", err)
	}
	var count int
	if err := f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM transactional_email_suppressions WHERE recipient=$1`, recipient).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("suppression count=%d, want one", count)
	}
	sender := &flakySender{}
	outbox, err := NewOutbox(f.DB.Querier(), box, sender, clock.Real{}, 3, 3*time.Minute, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := outbox.Process(context.Background(), 10); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := f.Pool.QueryRow(context.Background(), `SELECT status FROM transactional_email_outbox WHERE id=$1::uuid`, queuedID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "dead" || sender.calls != 0 {
		t.Fatalf("queued bounced message status=%s provider calls=%d", status, sender.calls)
	}
	if _, err := queue.Enqueue(context.Background(), "future:"+ids.New(), recipient, TemplatePasswordReset, Data{"url": "https://example.com/reset"}); !errors.Is(err, ErrSuppressedRecipient) {
		t.Fatalf("Enqueue to suppressed recipient err=%v", err)
	}
}
