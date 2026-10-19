//go:build integration

package website

import (
	"context"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/outbound"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

func outboundEventsForTest(t testing.TB, database *db.DB) handling.OutboundEvents {
	t.Helper()
	events, err := outbound.NewRepository(database.Querier(), database, nil)
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestIntegrationWebsiteRepliesPublishLocallyThroughSharedReservation(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	session := fx.newSession(t)
	inbound, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "Can someone help?")
	if err != nil {
		t.Fatal(err)
	}
	var accountAddress string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT from_address::text FROM channel_accounts WHERE id=$1::uuid`, fx.accountID).Scan(&accountAddress); err != nil {
		t.Fatal(err)
	}
	reservation := delivery.ReplyReservation{OrganizationID: fx.orgID, ConversationID: session.ConversationID, AccountID: fx.accountID,
		Channel: "website", Body: "A teammate will be with you shortly.", ClientRequestID: ids.New(), SourceMessageID: inbound.ID,
		ReviewerID: fx.reviewerID,
		Envelope:   delivery.ReplyEnvelope{FromAddress: accountAddress, To: []delivery.ReplyMailbox{{Address: "visitor:" + session.ID}}}}
	replies, err := delivery.NewReplyCoordinator(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		t.Fatal(err)
	}
	first, err := replies.PublishWebsite(ctx, reservation)
	if err != nil || first.State != "submitted" {
		t.Fatalf("PublishWebsite = (%+v,%v)", first, err)
	}
	replay, err := replies.PublishWebsite(ctx, reservation)
	if err != nil || replay.State != "submitted" {
		t.Fatalf("website reply replay = (%+v,%v)", replay, err)
	}
	reservation.ClientRequestID = ids.New()
	reservation.Body = "I can also help with the next step."
	if _, err := replies.PublishWebsite(ctx, reservation); err != nil {
		t.Fatalf("supplemental website reply: %v", err)
	}
	page, err := fx.service.ListMessages(ctx, session.Token, websiteTestOrigin, "", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Messages) != 3 || page.Messages[1].State != "submitted" || page.Messages[2].State != "submitted" {
		t.Fatalf("visitor messages after local reply publication = %+v", page.Messages)
	}
	var queued, unknown int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE delivery_status='queued'),count(*) FILTER (WHERE delivery_status='unknown') FROM messages WHERE conversation_id=$1::uuid AND direction='outbound'`, session.ConversationID).Scan(&queued, &unknown); err != nil {
		t.Fatal(err)
	}
	if queued != 0 || unknown != 0 {
		t.Fatalf("local publication left queued/uncertain replies: queued=%d unknown=%d", queued, unknown)
	}
}

func TestIntegrationAutomaticWebsiteReplyDoesNotClearReopenedOrUnread(t *testing.T) {
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	session := fx.newSession(t)
	_, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "Earlier question")
	if err != nil {
		t.Fatal(err)
	}
	fx.f.Exec(t, ctx, `UPDATE conversations SET status='resolved',resolved_at=clock_timestamp() WHERE id=$1::uuid`, session.ConversationID)
	fx.f.Exec(t, ctx, `INSERT INTO conversation_read_states(org_id,conversation_id,user_id,last_read_at) VALUES($1::uuid,$2::uuid,$3::uuid,clock_timestamp())`,
		fx.orgID, session.ConversationID, fx.reviewerID)
	inbound, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "Please ask the team to follow up")
	if err != nil {
		t.Fatal(err)
	}
	fallback := "A teammate will be with you shortly."
	policyID, agentID := setWebsiteTestPolicy(t, fx, "safe_auto", fallback)
	policySnapshot := websiteAgentPolicySnapshot(t, fx.f, fx.orgID, policyID, agentID, "safe_auto", fallback)
	draftID, requestID := ids.New(), ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO drafts(id,org_id,conversation_id,channel,status,body_text,source,content_hash,source_message_id,reply_intent,auto_reply_state,auto_request_id,policy_snapshot)
		VALUES($1::uuid,$2::uuid,$3::uuid,'website','proposed',$4,'agent',repeat('0',64),$5::uuid,'team_followup','queued',$6::uuid,$7::jsonb)`,
		draftID, fx.orgID, session.ConversationID, fallback, inbound.ID, requestID, policySnapshot)
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	sender, err := delivery.NewAutomaticReplySender(fx.f.DB.Querier(), fx.f.DB, handling.NewPostgresAutomaticReplyPolicy(), outboundEventsForTest(t, fx.f.DB), box, email.Deps{Clock: clock.Real{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	attempted, err := sender.SendPending(ctx, 5)
	if err != nil || attempted != 1 {
		t.Fatalf("SendPending = (%d,%v), want one local publication", attempted, err)
	}
	var autoState, draftStatus, outboundState, providerID string
	if err := fx.f.Pool.QueryRow(ctx, `SELECT auto_reply_state,status FROM drafts WHERE id=$1::uuid`, draftID).Scan(&autoState, &draftStatus); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT delivery_status,COALESCE(provider_message_id,'') FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, fx.orgID, requestID).Scan(&outboundState, &providerID); err != nil {
		t.Fatal(err)
	}
	if autoState != "sent" || draftStatus != "sent" || outboundState != "submitted" || providerID != "" {
		t.Fatalf("automatic website reply result: draft=(%s,%s) message=(%s,%q)", autoState, draftStatus, outboundState, providerID)
	}
	var reopened, unread bool
	if err := fx.f.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM conversation_activity_events reopened_event
			WHERE reopened_event.org_id=$1::uuid AND reopened_event.conversation_id=$2::uuid
			  AND reopened_event.kind='reopened'
			  AND reopened_event.created_at>COALESCE((
				SELECT max(done.created_at) FROM conversation_activity_events done
				WHERE done.org_id=$1::uuid AND done.conversation_id=$2::uuid
				  AND done.kind IN ('teammate_replied','resolved')
			  ),'-infinity'::timestamptz)
		)`, fx.orgID, session.ConversationID).Scan(&reopened); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM messages inbound
			LEFT JOIN conversation_read_states receipt
			  ON receipt.org_id=inbound.org_id AND receipt.conversation_id=inbound.conversation_id AND receipt.user_id=$3::uuid
			WHERE inbound.org_id=$1::uuid AND inbound.conversation_id=$2::uuid
			  AND inbound.direction='inbound'
			  AND inbound.created_at>COALESCE(receipt.last_read_at,'-infinity'::timestamptz)
		)`, fx.orgID, session.ConversationID, fx.reviewerID).Scan(&unread); err != nil {
		t.Fatal(err)
	}
	if !reopened || !unread {
		t.Fatalf("automatic reply cleared reopened/unread state: reopened=%v unread=%v", reopened, unread)
	}
	var teammateEvents int
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM conversation_activity_events WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND kind='teammate_replied'`, fx.orgID, session.ConversationID).Scan(&teammateEvents); err != nil {
		t.Fatal(err)
	}
	if teammateEvents != 0 {
		t.Fatalf("automatic reply created %d teammate reply events", teammateEvents)
	}
	if _, err := fx.f.Pool.Exec(ctx, `INSERT INTO conversation_activity_events(org_id,conversation_id,kind) VALUES($1::uuid,$2::uuid,'teammate_replied')`, fx.orgID, session.ConversationID); err == nil {
		t.Fatal("teammate reply event without actor was accepted")
	}
	page, err := fx.service.ListMessages(ctx, session.Token, websiteTestOrigin, "", 20)
	if err != nil || len(page.Messages) != 4 || page.Messages[2].Body != fallback || page.Messages[3].Kind != "contact_request" || page.Messages[3].ContactRequest == nil {
		t.Fatalf("visitor messages after automatic publication = (%+v,%v)", page, err)
	}
}
