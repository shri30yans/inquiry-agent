//go:build integration

package conversations

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// TestIntegrationTenantRelationshipsRejectCrossOrganizationLinks verifies the
// tenant boundaries at the database layer, including valid same-org records.
func TestIntegrationTenantRelationshipsRejectCrossOrganizationLinks(t *testing.T) {
	fixture := dbtest.New(t)
	ctx := context.Background()
	tx, err := fixture.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	orgA, orgB := ids.New(), ids.New()
	userA, userB := ids.New(), ids.New()
	accountA, accountB := ids.New(), ids.New()
	customerA, customerATarget, customerB := ids.New(), ids.New(), ids.New()
	conversationA, conversationB := ids.New(), ids.New()
	validMessage := ids.New()

	for _, org := range []struct{ id, slug string }{
		{orgA, "tenant-a-" + orgA},
		{orgB, "tenant-b-" + orgB},
	} {
		execTenantFixture(t, ctx, tx, `INSERT INTO organizations (id, name, slug, status) VALUES ($1::uuid, 'Tenant test', $2, 'active')`, org.id, org.slug)
	}
	for _, user := range []struct{ id, email string }{
		{userA, "a-" + userA + "@example.test"},
		{userB, "b-" + userB + "@example.test"},
	} {
		execTenantFixture(t, ctx, tx, `INSERT INTO users (id, email, display_name) VALUES ($1::uuid, $2, 'Tenant test')`, user.id, user.email)
	}
	execTenantFixture(t, ctx, tx, `INSERT INTO organization_memberships (org_id, user_id, role, status) VALUES ($1::uuid, $2::uuid, 'agent', 'active')`, orgA, userA)
	execTenantFixture(t, ctx, tx, `INSERT INTO organization_memberships (org_id, user_id, role, status) VALUES ($1::uuid, $2::uuid, 'agent', 'active')`, orgB, userB)
	for _, account := range []struct{ id, org, address string }{
		{accountA, orgA, "inbox-a-" + accountA + "@example.test"},
		{accountB, orgB, "inbox-b-" + accountB + "@example.test"},
	} {
		execTenantFixture(t, ctx, tx, `
			INSERT INTO channel_accounts (id, org_id, channel, provider, from_address)
			VALUES ($1::uuid, $2::uuid, 'email', 'imap_smtp', $3)`, account.id, account.org, account.address)
	}
	execTenantFixture(t, ctx, tx, `INSERT INTO customers (id, org_id, display_name) VALUES ($1::uuid, $2::uuid, 'Customer A')`, customerA, orgA)
	execTenantFixture(t, ctx, tx, `INSERT INTO customers (id, org_id, display_name) VALUES ($1::uuid, $2::uuid, 'Customer A target')`, customerATarget, orgA)
	execTenantFixture(t, ctx, tx, `INSERT INTO customers (id, org_id, display_name) VALUES ($1::uuid, $2::uuid, 'Customer B')`, customerB, orgB)

	// These valid rows establish a complete same-organization path through
	// membership, account, contact, conversation, and message.
	insertConversation(t, ctx, tx, conversationA, orgA, accountA, customerA, userA)
	insertConversation(t, ctx, tx, conversationB, orgB, accountB, customerB, userB)
	execTenantFixture(t, ctx, tx, `
		INSERT INTO customer_identities (org_id, customer_id, kind, value, raw_value, channel)
		VALUES ($1::uuid, $2::uuid, 'email', $3, $3, 'manual')`, orgA, customerA, "customer-"+customerA+"@example.test")
	execTenantFixture(t, ctx, tx, `UPDATE customers SET merged_into = $2::uuid, merged_at = now() WHERE id = $1::uuid`, customerA, customerATarget)
	execTenantFixture(t, ctx, tx, `
		INSERT INTO messages (id, org_id, conversation_id, account_id, direction, channel, body_text, sent_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'inbound', 'email', 'hello', now())`,
		validMessage, orgA, conversationA, accountA)

	// Parent-context constraints also reject mismatches inside one tenant.
	conversationSameOrg := ids.New()
	insertConversation(t, ctx, tx, conversationSameOrg, orgA, accountA, customerATarget, userA)
	expectTenantFK(t, ctx, tx, `INSERT INTO drafts(org_id,conversation_id,channel,body_text,source,source_message_id,content_hash)
		VALUES($1::uuid,$2::uuid,'email','wrong source','agent',$3::uuid,repeat('a',64))`, orgA, conversationSameOrg, validMessage)
	expectTenantFK(t, ctx, tx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,body_text,sent_at,source_message_id,delivery_status)
		VALUES($1::uuid,$2::uuid,$3::uuid,'outbound','email','wrong source',now(),$4::uuid,'queued')`, orgA, conversationSameOrg, accountA, validMessage)

	reservedMessage := ids.New()
	execTenantFixture(t, ctx, tx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,body_text,sent_at,send_intent_hash,delivery_status)
		VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'outbound','email','approved body',now(),decode(repeat('ab',32),'hex'),'queued')`, reservedMessage, orgA, conversationA, accountA)
	mutation, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, mutationErr := mutation.Exec(ctx, `UPDATE messages SET body_text='changed after reservation' WHERE id=$1::uuid`, reservedMessage)
	if !dbtest.IsPgCheckViolation(mutationErr) {
		t.Fatalf("immutable envelope mutation: %v", mutationErr)
	}
	if err := mutation.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	// Delivery evidence can advance while the approved envelope stays fixed.
	execTenantFixture(t, ctx, tx, `UPDATE messages SET delivery_status='accepted_by_provider' WHERE id=$1::uuid`, reservedMessage)

	// The account, contact, and assignee must each belong to the conversation's
	// organization. Savepoints isolate expected FK errors without abandoning the
	// valid fixture rows in the outer transaction.
	expectTenantFK(t, ctx, tx, `
		INSERT INTO conversations (org_id, account_id, channel)
		VALUES ($1::uuid, $2::uuid, 'email')`, orgA, accountB)
	expectTenantFK(t, ctx, tx, `
		INSERT INTO conversations (org_id, account_id, channel, customer_id)
		VALUES ($1::uuid, $2::uuid, 'email', $3::uuid)`, orgA, accountA, customerB)
	expectTenantFK(t, ctx, tx, `
		INSERT INTO conversations (org_id, account_id, channel, assignee_user_id)
		VALUES ($1::uuid, $2::uuid, 'email', $3::uuid)`, orgA, accountA, userB)
	expectTenantFK(t, ctx, tx, `
		INSERT INTO customer_identities (org_id, customer_id, kind, value, raw_value, channel)
		VALUES ($1::uuid, $2::uuid, 'email', $3, $3, 'manual')`, orgA, customerB, "bad-"+customerB+"@example.test")
	expectTenantFK(t, ctx, tx, `UPDATE customers SET merged_into = $2::uuid, merged_at = now() WHERE id = $1::uuid`, customerATarget, customerB)
	expectTenantFK(t, ctx, tx, `
		INSERT INTO provider_sync_state (account_id, org_id, sync_scope)
		VALUES ($1::uuid, $2::uuid, 'INBOX')`, accountB, orgA)
	expectTenantFK(t, ctx, tx, `
		INSERT INTO provider_events (org_id, account_id, provider, delivery_id, event_type)
		VALUES ($1::uuid, $2::uuid, 'test', $3, 'message')`, orgA, accountB, "delivery-"+ids.New())

	// A message must belong to the same organization and same channel account as
	// its conversation; matching the org on both independent links is not enough.
	expectTenantFK(t, ctx, tx, `
		INSERT INTO messages (org_id, conversation_id, account_id, direction, channel, body_text, sent_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'inbound', 'email', 'wrong account', now())`,
		orgA, conversationA, accountB)
	expectTenantFK(t, ctx, tx, `
		INSERT INTO messages (org_id, conversation_id, account_id, direction, channel, body_text, sent_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'inbound', 'email', 'wrong tenant', now())`,
		orgA, conversationB, accountB)
}

func insertConversation(t *testing.T, ctx context.Context, tx pgx.Tx, id, org, account, customer, assignee string) {
	t.Helper()
	execTenantFixture(t, ctx, tx, `
		INSERT INTO conversations (id, org_id, account_id, channel, customer_id, assignee_user_id)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'email', $4::uuid, $5::uuid)`,
		id, org, account, customer, assignee)
}

func execTenantFixture(t *testing.T, ctx context.Context, tx pgx.Tx, query string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		t.Fatalf("execute tenant fixture: %v", err)
	}
}

func expectTenantFK(t *testing.T, ctx context.Context, tx pgx.Tx, query string, args ...any) {
	t.Helper()
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		t.Fatalf("begin FK savepoint: %v", err)
	}
	_, execErr := savepoint.Exec(ctx, query, args...)
	if execErr == nil {
		_ = savepoint.Rollback(ctx)
		t.Fatalf("cross-organization relationship unexpectedly succeeded:\n%s", query)
	}
	if !dbtest.IsPgForeignKeyViolation(execErr) {
		_ = savepoint.Rollback(ctx)
		t.Fatalf("expected foreign-key violation, got %v", execErr)
	}
	if err := savepoint.Rollback(ctx); err != nil {
		t.Fatalf("rollback FK savepoint: %v", err)
	}
}
