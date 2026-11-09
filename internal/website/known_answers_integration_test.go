//go:build integration

package website

import (
	"context"
	"sync"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

func applyKnownAnswers(ctx context.Context, fx *websiteFixture, limit int) (int, error) {
	coordinator, err := delivery.NewReplyCoordinator(fx.f.DB.Querier(), fx.f.DB)
	if err != nil {
		return 0, err
	}
	return handling.ApplyKnownAnswers(ctx, fx.f.DB.Querier(), fx.f.DB, coordinator, limit)
}

func knownAnswerFixture(t *testing.T, mode string) (*websiteFixture, string) {
	t.Helper()
	fx := newWebsiteFixture(t)
	ctx := context.Background()
	policy := ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO handling_policies(id,org_id,name,response_mode) VALUES($1::uuid,$2::uuid,'Known answers',$3)`, policy, fx.orgID, mode)
	fx.f.Exec(t, ctx, `UPDATE channel_policy_assignments SET handling_policy_id=$3::uuid WHERE org_id=$1::uuid AND channel_account_id=$2::uuid AND is_default`, fx.orgID, fx.accountID, policy)
	answer := ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO policy_known_answers(id,org_id,policy_id,name,reply) VALUES($1::uuid,$2::uuid,$3::uuid,'Hours','We open at 9 am.')`, answer, fx.orgID, policy)
	fx.f.Exec(t, ctx, `INSERT INTO policy_known_answer_phrases(org_id,policy_id,answer_id,phrase) VALUES($1::uuid,$2::uuid,$3::uuid,'When do you open?')`, fx.orgID, policy, answer)
	return fx, policy
}

func knownAnswerSender(t *testing.T, fx *websiteFixture) *delivery.AutomaticReplySender {
	t.Helper()
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	sender, err := delivery.NewAutomaticReplySender(fx.f.DB.Querier(), fx.f.DB, handling.NewPostgresAutomaticReplyPolicy(), outboundEventsForTest(t, fx.f.DB), box, email.Deps{Clock: clock.Real{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return sender
}

func TestIntegrationKnownAnswerPrecedesAIAndSendsOnceWithoutAgent(t *testing.T) {
	fx, _ := knownAnswerFixture(t, "safe_auto")
	ctx := context.Background()
	session := fx.newSession(t)
	_, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "  WHEN  do you open?  ")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := applyKnownAnswers(ctx, fx, 1000)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	sender := knownAnswerSender(t, fx)
	for i := 0; i < 2; i++ {
		if _, err := sender.SendPending(ctx, 1000); err != nil {
			t.Fatal(err)
		}
	}
	var drafts, outbound int
	var body, source string
	var ai bool
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM drafts WHERE conversation_id=$1::uuid`, session.ConversationID).Scan(&drafts); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*),min(body_text),bool_or(ai_generated) FROM messages WHERE conversation_id=$1::uuid AND direction='outbound'`, session.ConversationID).Scan(&outbound, &body, &ai); err != nil {
		t.Fatal(err)
	}
	if err := fx.f.Pool.QueryRow(ctx, `SELECT source FROM drafts WHERE conversation_id=$1::uuid`, session.ConversationID).Scan(&source); err != nil {
		t.Fatal(err)
	}
	if drafts != 1 || outbound != 1 || body != "We open at 9 am." || ai || source != "known_answer" {
		t.Fatalf("drafts=%d outbound=%d body=%q ai=%v source=%q", drafts, outbound, body, ai, source)
	}
}

func TestIntegrationKnownAnswerApprovalAndChangedAnswerNeverAutoSend(t *testing.T) {
	for _, mode := range []string{"draft_only", "safe_auto"} {
		t.Run(mode, func(t *testing.T) {
			fx, policy := knownAnswerFixture(t, mode)
			ctx := context.Background()
			session := fx.newSession(t)
			if _, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "When do you open?"); err != nil {
				t.Fatal(err)
			}
			if _, err := applyKnownAnswers(ctx, fx, 1000); err != nil {
				t.Fatal(err)
			}
			if mode == "safe_auto" {
				fx.f.Exec(t, ctx, `UPDATE policy_known_answers SET reply='We open at 10 am.' WHERE org_id=$1::uuid AND policy_id=$2::uuid`, fx.orgID, policy)
			}
			if _, err := knownAnswerSender(t, fx).SendPending(ctx, 1000); err != nil {
				t.Fatal(err)
			}
			var sent int
			if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM messages WHERE conversation_id=$1::uuid AND direction='outbound'`, session.ConversationID).Scan(&sent); err != nil {
				t.Fatal(err)
			}
			if sent != 0 {
				t.Fatal("review-only or changed answer was sent")
			}
		})
	}
}

func TestIntegrationPolicyEscalationsDoNotLeakAcrossChannels(t *testing.T) {
	fx, policy := knownAnswerFixture(t, "safe_auto")
	ctx := context.Background()
	rule := ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO escalation_rules(id,org_id,name,match_text,sla_minutes) VALUES($1::uuid,$2::uuid,'Urgent','urgent',30)`, rule, fx.orgID)
	first := fx.newSession(t)
	if _, _, err := fx.service.PostMessage(ctx, first.Token, websiteTestOrigin, ids.New(), "urgent"); err != nil {
		t.Fatal(err)
	}
	fx.f.Exec(t, ctx, `INSERT INTO policy_escalation_rules(org_id,policy_id,rule_id) VALUES($1::uuid,$2::uuid,$3::uuid)`, fx.orgID, policy, rule)
	second := fx.newSession(t)
	if _, _, err := fx.service.PostMessage(ctx, second.Token, websiteTestOrigin, ids.New(), "urgent"); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{first.ConversationID: "open", second.ConversationID: "needs_attention"} {
		var status string
		if err := fx.f.Pool.QueryRow(ctx, `SELECT status FROM conversations WHERE id=$1::uuid`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != want {
			t.Fatalf("%s status=%s want=%s", id, status, want)
		}
	}
}

func TestIntegrationKnownPhraseUniquenessAndTenantIsolation(t *testing.T) {
	fx, policy := knownAnswerFixture(t, "safe_auto")
	ctx := context.Background()
	answer := ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO policy_known_answers(id,org_id,policy_id,name,reply) VALUES($1::uuid,$2::uuid,$3::uuid,'Duplicate','Different reply')`, answer, fx.orgID, policy)
	if _, err := fx.f.Pool.Exec(ctx, `INSERT INTO policy_known_answer_phrases(org_id,policy_id,answer_id,phrase) VALUES($1::uuid,$2::uuid,$3::uuid,' WHEN   DO YOU OPEN? ')`, fx.orgID, policy, answer); err == nil {
		t.Fatal("ambiguous phrase must be rejected by database")
	}
	other := newWebsiteFixture(t)
	rule := ids.New()
	fx.f.Exec(t, ctx, `INSERT INTO escalation_rules(id,org_id,name,match_text) VALUES($1::uuid,$2::uuid,'Urgent','urgent')`, rule, other.orgID)
	if _, err := fx.f.Pool.Exec(ctx, `INSERT INTO policy_escalation_rules(org_id,policy_id,rule_id) VALUES($1::uuid,$2::uuid,$3::uuid)`, fx.orgID, policy, rule); err == nil {
		t.Fatal("cross-tenant escalation rule must be rejected")
	}
	if _, err := fx.f.Pool.Exec(ctx, `INSERT INTO policy_known_answers(org_id,policy_id,name,reply) VALUES($1::uuid,$2::uuid,'Cross tenant','No')`, other.orgID, policy); err == nil {
		t.Fatal("cross-tenant policy answer must be rejected")
	}
	if _, err := fx.f.Pool.Exec(ctx, `DELETE FROM channel_policy_assignments WHERE channel_account_id=$1::uuid`, fx.accountID); err == nil {
		t.Fatal("channel cannot lose its required default policy")
	}
}

func TestIntegrationKnownAnswerHumanApprovalPreservesProvenanceOnReplay(t *testing.T) {
	for _, edited := range []bool{false, true} {
		t.Run(map[bool]string{false: "unchanged", true: "edited"}[edited], func(t *testing.T) {
			fx, _ := knownAnswerFixture(t, "draft_only")
			ctx := context.Background()
			session := fx.newSession(t)
			inbound, _, err := fx.service.PostMessage(ctx, session.Token, websiteTestOrigin, ids.New(), "When do you open?")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := applyKnownAnswers(ctx, fx, 1000); err != nil {
				t.Fatal(err)
			}
			var draft, address string
			if err := fx.f.Pool.QueryRow(ctx, `SELECT id::text FROM drafts WHERE conversation_id=$1::uuid`, session.ConversationID).Scan(&draft); err != nil {
				t.Fatal(err)
			}
			if err := fx.f.Pool.QueryRow(ctx, `SELECT from_address::text FROM channel_accounts WHERE id=$1::uuid`, fx.accountID).Scan(&address); err != nil {
				t.Fatal(err)
			}
			reviewer := ids.New()
			fx.f.Exec(t, ctx, `INSERT INTO users(id,email,display_name) VALUES($1::uuid,$2,'Reviewer')`, reviewer, reviewer+"@example.test")
			fx.f.Exec(t, ctx, `INSERT INTO organization_memberships(org_id,user_id,role,status) VALUES($1::uuid,$2::uuid,'owner','active')`, fx.orgID, reviewer)
			body := "We open at 9 am."
			if edited {
				body += " Closed Sundays."
			}
			reservation := delivery.ReplyReservation{OrganizationID: fx.orgID, ConversationID: session.ConversationID, AccountID: fx.accountID,
				Channel: "website", Body: body, ClientRequestID: ids.New(), SourceMessageID: inbound.ID,
				DraftID: draft, ReviewerID: reviewer, AIGenerated: true,
				Envelope: delivery.ReplyEnvelope{FromAddress: address, To: []delivery.ReplyMailbox{{Address: "visitor:" + session.ID}}}}
			replies, err := delivery.NewReplyCoordinator(fx.f.DB.Querier(), fx.f.DB)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				result, err := replies.PublishWebsite(ctx, reservation)
				if err != nil || result.State != "submitted" {
					t.Fatalf("approval/replay %d = %+v, %v", i, result, err)
				}
			}
			var count int
			var ai bool
			var source string
			if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*),bool_or(ai_generated) FROM messages WHERE conversation_id=$1::uuid AND direction='outbound'`, session.ConversationID).Scan(&count, &ai); err != nil {
				t.Fatal(err)
			}
			if err := fx.f.Pool.QueryRow(ctx, `SELECT source FROM drafts WHERE id=$1::uuid`, draft).Scan(&source); err != nil {
				t.Fatal(err)
			}
			if count != 1 || ai || source != "known_answer" {
				t.Fatalf("count=%d AI=%v source=%s", count, ai, source)
			}
		})
	}
}

func TestIntegrationFixedAnswersRetainProviderSafetyChecks(t *testing.T) {
	for _, channel := range []string{"whatsapp", "email"} {
		t.Run(channel, func(t *testing.T) {
			fx := newWebsiteFixture(t)
			ctx := context.Background()
			account := fx.accountID
			if channel == "email" {
				account = ids.New()
				fx.f.Exec(t, ctx, `INSERT INTO channel_accounts(id,org_id,channel,provider,status,from_address,inbox_status,outbox_status,settings) VALUES($1::uuid,$2::uuid,'email','imap_smtp','active','support@example.test','connected','connected','{"imap_host":"imap.example.test"}'::jsonb)`, account, fx.orgID)
			}
			policy, answer, conversation, source := ids.New(), ids.New(), ids.New(), ids.New()
			fx.f.Exec(t, ctx, `INSERT INTO handling_policies(id,org_id,name,response_mode) VALUES($1::uuid,$2::uuid,'Fixed safety','safe_auto')`, policy, fx.orgID)
			fx.f.Exec(t, ctx, `UPDATE channel_policy_assignments SET handling_policy_id=$3::uuid WHERE org_id=$1::uuid AND channel_account_id=$2::uuid AND is_default`, fx.orgID, account, policy)
			fx.f.Exec(t, ctx, `INSERT INTO policy_known_answers(id,org_id,policy_id,name,reply) VALUES($1::uuid,$2::uuid,$3::uuid,'Hours','9 am')`, answer, fx.orgID, policy)
			fx.f.Exec(t, ctx, `INSERT INTO policy_known_answer_phrases(org_id,policy_id,answer_id,phrase) VALUES($1::uuid,$2::uuid,$3::uuid,'Hours?')`, fx.orgID, policy, answer)
			fx.f.Exec(t, ctx, `INSERT INTO conversations(id,org_id,account_id,channel,status,message_count,last_message_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4,'open',1,now())`, conversation, fx.orgID, account, channel)
			headers, from := `{}`, "+15550002222"
			if channel == "email" {
				headers, from = `{"Auto-Submitted":"auto-replied"}`, "customer@example.test"
			}
			fx.f.Exec(t, ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,provider_message_id,from_addr,body_text,sent_at,headers) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'inbound',$5,$6,$7,'Hours?',now()-interval '25 hours',$8::jsonb)`, source, fx.orgID, conversation, account, channel, "safety-"+source, from, headers)
			if _, err := applyKnownAnswers(ctx, fx, 1000); err != nil {
				t.Fatal(err)
			}
			var draft string
			if err := fx.f.Pool.QueryRow(ctx, `SELECT id::text FROM drafts WHERE source_message_id=$1::uuid AND source='known_answer' AND auto_reply_state='queued'`, source).Scan(&draft); err != nil {
				t.Fatal(err)
			}
			box, err := secrets.NewRegistry(make([]byte, 32))
			if err != nil {
				t.Fatal(err)
			}
			sender, err := delivery.NewAutomaticReplySender(fx.f.DB.Querier(), fx.f.DB, handling.NewPostgresAutomaticReplyPolicy(), outboundEventsForTest(t, fx.f.DB), box, email.Deps{Clock: clock.Real{}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sender.SendPending(ctx, 1000); err != nil {
				t.Fatal(err)
			}
			var state string
			if err := fx.f.Pool.QueryRow(ctx, `SELECT auto_reply_state FROM drafts WHERE id=$1::uuid`, draft).Scan(&state); err != nil {
				t.Fatal(err)
			}
			if state != "skipped" {
				t.Fatalf("unsafe fixed reply state=%s", state)
			}
			var count int
			if err := fx.f.Pool.QueryRow(ctx, `SELECT count(*) FROM messages WHERE conversation_id=$1::uuid AND direction='outbound'`, conversation).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatal("unsafe fixed reply reserved an outbound message")
			}
		})
	}
}
