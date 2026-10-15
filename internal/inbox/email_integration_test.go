//go:build integration

package inbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/blobstore"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

func newTestEmailSyncer(t *testing.T, f *dbtest.Fixture) *EmailSyncer {
	t.Helper()
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	files, err := blobstore.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	syncer, err := NewEmailSyncer(f.DB, box, email.Deps{}, files)
	if err != nil {
		t.Fatalf("NewEmailSyncer: %v", err)
	}
	return syncer
}

func TestIntegrationEmailSyncAllowsOneSyncPerAccount(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	first, second := newTestEmailSyncer(t, f), newTestEmailSyncer(t, f)
	accountID := ids.New()

	unlock, err := first.lockAccount(ctx, accountID)
	if err != nil {
		t.Fatalf("first lock: %v", err)
	}
	if _, err := second.lockAccount(ctx, accountID); !errors.Is(err, ErrSyncInProgress) {
		t.Fatalf("concurrent lock err = %v, want ErrSyncInProgress", err)
	}
	otherUnlock, err := second.lockAccount(ctx, ids.New())
	if err != nil {
		t.Fatalf("lock for a different account: %v", err)
	}
	otherUnlock()

	unlock()
	again, err := second.lockAccount(ctx, accountID)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	again()
}

func TestIntegrationEmailSyncRejectsInactiveAccount(t *testing.T) {
	f := dbtest.New(t)
	syncer := newTestEmailSyncer(t, f)
	if _, err := syncer.SyncAccount(context.Background(), ids.New(), ids.New()); !errors.Is(err, ErrAccountNotSyncable) {
		t.Fatalf("SyncAccount for an unknown account err = %v, want ErrAccountNotSyncable", err)
	}
}

func TestIntegrationEmailInboundReopensWaitingAndResolvedConversation(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	orgID, accountID, conversationID := ids.New(), ids.New(), ids.New()
	threadID := "email-thread-" + ids.New()
	f.Exec(t, ctx, `INSERT INTO organizations (id,name,slug,status) VALUES ($1::uuid,'Email lifecycle test',$2,'active')`, orgID, "email-life-"+ids.New())
	f.Exec(t, ctx, `INSERT INTO channel_accounts (id,org_id,channel,provider,status,display_name,from_address,settings,inbox_status,outbox_status) VALUES ($1::uuid,$2::uuid,'email','imap_smtp','active','Support','support@example.com','{"test":true}'::jsonb,'connected','connected')`, accountID, orgID)
	f.Exec(t, ctx, `INSERT INTO conversations (id,org_id,account_id,channel,provider_thread_id,status,resolved_at) VALUES ($1::uuid,$2::uuid,$3::uuid,'email',$4,'resolved',now())`, conversationID, orgID, accountID, threadID)
	syncer := newTestEmailSyncer(t, f)
	message := email.InboundMessage{
		ProviderMessageID: "provider-email-1",
		ProviderThreadID:  threadID,
		InternetMessageID: "email-life-1@example.com",
		Date:              time.Now().UTC(),
		From:              email.Mailbox{Address: "customer@example.com", DisplayName: "Customer"},
		Subject:           "Checking in",
		TextBody:          "Is this still available?",
		Headers:           map[string]string{},
	}
	if err := syncer.storeInbound(ctx, orgID, accountID, message); err != nil {
		t.Fatalf("store inbound email: %v", err)
	}
	var status string
	var resolvedAtPresent bool
	if err := f.Pool.QueryRow(ctx, `SELECT status,resolved_at IS NOT NULL FROM conversations WHERE id=$1::uuid`, conversationID).Scan(&status, &resolvedAtPresent); err != nil {
		t.Fatalf("load conversation after resolved reply: %v", err)
	}
	if status != "open" || resolvedAtPresent {
		t.Fatalf("conversation after resolved reply = (%q,resolved=%v), want open with no resolved_at", status, resolvedAtPresent)
	}

	f.Exec(t, ctx, `UPDATE conversations SET status='waiting_customer',resolved_at=NULL WHERE id=$1::uuid`, conversationID)
	message.ProviderMessageID = "provider-email-2"
	message.InternetMessageID = "email-life-2@example.com"
	message.Date = time.Now().UTC().Add(time.Second)
	if err := syncer.storeInbound(ctx, orgID, accountID, message); err != nil {
		t.Fatalf("store second inbound email: %v", err)
	}
	if err := f.Pool.QueryRow(ctx, `SELECT status FROM conversations WHERE id=$1::uuid`, conversationID).Scan(&status); err != nil {
		t.Fatalf("load conversation after waiting reply: %v", err)
	}
	if status != "open" {
		t.Fatalf("conversation after waiting reply = %q, want open", status)
	}
}
