//go:build integration

package analytics

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/channels"
	"github.com/zyphrlabs/inquiry-agent/internal/contacts"
	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/delivery"
	"github.com/zyphrlabs/inquiry-agent/internal/handling"
	"github.com/zyphrlabs/inquiry-agent/internal/knowledge"
	"github.com/zyphrlabs/inquiry-agent/internal/leads"
	"github.com/zyphrlabs/inquiry-agent/internal/outbound"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/presence"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
)

func TestIntegrationAnalyticsPilotMeasuresReconcileWithSourceRows(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	org, actor := ids.New(), ids.New()
	f.Exec(t, ctx, `INSERT INTO organizations(id,name,slug,status) VALUES($1::uuid,'Analytics pilot',$2,'active')`, org, "analytics-"+org)
	f.Exec(t, ctx, `INSERT INTO users(id,email,display_name) VALUES($1::uuid,$2,'Analytics teammate')`, actor, actor+"@example.test")
	f.Exec(t, ctx, `INSERT INTO organization_memberships(org_id,user_id,role,status) VALUES($1::uuid,$2::uuid,'owner','active')`, org, actor)
	channelRepo, err := channels.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	account, err := channelRepo.Create(ctx, org, channels.NewAccount{Channel: "website", Provider: "website_api", Name: "Analytics", Address: "website-" + org, Settings: []byte(`{"allowed_origins":["https://analytics.example.test"]}`), Capabilities: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	contactRepo, err := contacts.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	contactService, err := contacts.NewService(contactRepo)
	if err != nil {
		t.Fatal(err)
	}
	presenceRepo, err := presence.NewPostgresRepository(f.DB.Querier())
	if err != nil {
		t.Fatal(err)
	}
	presenceService, err := presence.NewService(presenceRepo)
	if err != nil {
		t.Fatal(err)
	}
	captureRule, err := handling.NewContactCaptureRule(presenceService)
	if err != nil {
		t.Fatal(err)
	}
	web, err := website.NewService(f.DB.Querier(), f.DB, clock.Real{}, conversations.NewIngest(nil, 0, nil), contactService, captureRule)
	if err != nil {
		t.Fatal(err)
	}
	policyRepo, err := handling.NewPolicyRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := policyRepo.Create(ctx, org, actor, handling.PolicyInput{Name: "Analytics known answers", ResponseMode: "draft_only", HandoffMessage: handling.DefaultHandoffMessage,
		KnownAnswers: []handling.PolicyAnswer{{Name: "Hours", Phrases: []string{"When are you open?"}, Reply: "We open at nine."}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := policyRepo.AssignDefault(ctx, org, account, policy.ID, actor); err != nil {
		t.Fatal(err)
	}
	replies, err := delivery.NewReplyCoordinator(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	var address string
	if err := f.DB.Querier().QueryRow(ctx, `SELECT from_address::text FROM channel_accounts WHERE id=$1::uuid`, account).Scan(&address); err != nil {
		t.Fatal(err)
	}
	publish := func(session website.WebsiteSession, message website.WebsiteMessage, ai bool, reviewer, draft string) {
		t.Helper()
		_, err := replies.PublishWebsite(ctx, delivery.ReplyReservation{OrganizationID: org, ConversationID: session.ConversationID, AccountID: account, Channel: "website", Body: "Saved reply", ClientRequestID: ids.New(), SourceMessageID: message.ID, AIGenerated: ai, ReviewerID: reviewer, DraftID: draft,
			Envelope: delivery.ReplyEnvelope{FromAddress: address, To: []delivery.ReplyMailbox{{Address: "visitor:" + session.ID}}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	finishWithState := func(session website.WebsiteSession, message website.WebsiteMessage, state string) {
		t.Helper()
		messageID, _, err := replies.Reserve(ctx, delivery.ReplyReservation{OrganizationID: org, ConversationID: session.ConversationID, AccountID: account, Channel: "website", Body: "Provider result", ClientRequestID: ids.New(), SourceMessageID: message.ID,
			Envelope: delivery.ReplyEnvelope{FromAddress: address, To: []delivery.ReplyMailbox{{Address: "visitor:" + session.ID}}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := replies.Finish(ctx, org, session.ConversationID, messageID, "", state, "test delivery outcome"); err != nil {
			t.Fatal(err)
		}
	}
	session, err := web.CreateSession(ctx, account, "https://analytics.example.test")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = web.PostMessage(ctx, session.Token, "https://analytics.example.test", ids.New(), "I need an answer")
	if err != nil {
		t.Fatal(err)
	}
	if err := web.RequestContactFields(ctx, org, session.ConversationID, []website.QualificationField{{Key: "email", Label: "Email", Type: "email"}}); err != nil {
		t.Fatal(err)
	}
	if err := web.RespondContactRequest(ctx, session.Token, "https://analytics.example.test", "skip", contacts.SelfReportedWebsiteFields{}); err != nil {
		t.Fatal(err)
	}
	// A second request demonstrates the answered contact-capture state.
	answeredSession, err := web.CreateSession(ctx, account, "https://analytics.example.test")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = web.PostMessage(ctx, answeredSession.Token, "https://analytics.example.test", ids.New(), "Please email me")
	if err != nil {
		t.Fatal(err)
	}
	if err := web.RequestContactFields(ctx, org, answeredSession.ConversationID, []website.QualificationField{{Key: "email", Label: "Email", Type: "email"}}); err != nil {
		t.Fatal(err)
	}
	if err := web.RespondContactRequest(ctx, answeredSession.Token, "https://analytics.example.test", "answer", contacts.SelfReportedWebsiteFields{Email: "visitor@example.test"}); err != nil {
		t.Fatal(err)
	}
	failedSession, err := web.CreateSession(ctx, account, "https://analytics.example.test")
	if err != nil {
		t.Fatal(err)
	}
	failedInbound, _, err := web.PostMessage(ctx, failedSession.Token, "https://analytics.example.test", ids.New(), "A reply will fail")
	if err != nil {
		t.Fatal(err)
	}
	finishWithState(failedSession, failedInbound, "failed")
	unknownSession, err := web.CreateSession(ctx, account, "https://analytics.example.test")
	if err != nil {
		t.Fatal(err)
	}
	unknownInbound, _, err := web.PostMessage(ctx, unknownSession.Token, "https://analytics.example.test", ids.New(), "A reply is uncertain")
	if err != nil {
		t.Fatal(err)
	}
	finishWithState(unknownSession, unknownInbound, "unknown")
	box, err := secrets.NewRegistry(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	events, err := outbound.NewRepository(f.DB.Querier(), f.DB, box)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := events.Configure(ctx, org, "https://1.1.1.1/analytics"); err != nil {
		t.Fatal(err)
	}
	escalations, err := handling.NewEscalationRepository(f.DB.Querier(), f.DB, events)
	if err != nil {
		t.Fatal(err)
	}
	handoffSession, err := web.CreateSession(ctx, account, "https://analytics.example.test")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = web.PostMessage(ctx, handoffSession.Token, "https://analytics.example.test", ids.New(), "Please hand this off")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := escalations.TakeOver(ctx, org, handoffSession.ConversationID, actor, "Needs a teammate", nil, 30); err != nil {
		t.Fatal(err)
	}
	handoffReplySession, err := web.CreateSession(ctx, account, "https://analytics.example.test")
	if err != nil {
		t.Fatal(err)
	}
	handoffReplyInbound, _, err := web.PostMessage(ctx, handoffReplySession.Token, "https://analytics.example.test", ids.New(), "Handoff with reply")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := escalations.TakeOver(ctx, org, handoffReplySession.ConversationID, actor, "Needs a teammate", nil, 30); err != nil {
		t.Fatal(err)
	}
	publish(handoffReplySession, handoffReplyInbound, false, actor, "")
	events.SetHTTPDoer(analyticsWebhookDoer{status: http.StatusOK})
	if err := events.DeliverDue(ctx, 10); err != nil {
		t.Fatalf("confirm handoff webhook: %v", err)
	}
	failedDelivery, err := events.Record(ctx, f.DB.Querier(), org, outbound.EventLeadQualified, map[string]string{"fixture": "failed"})
	if err != nil {
		t.Fatal(err)
	}
	events.SetHTTPDoer(analyticsWebhookDoer{status: http.StatusBadGateway})
	if err := events.DeliverDue(ctx, 10); err == nil {
		t.Fatal("failed webhook delivery returned no error")
	}
	f.Exec(t, ctx, `UPDATE outbound_deliveries SET next_attempt_at=now()+interval '1 hour' WHERE org_id=$1::uuid AND id=$2::uuid`, org, failedDelivery)
	deadDelivery, err := events.Record(ctx, f.DB.Querier(), org, outbound.EventLeadQualified, map[string]string{"fixture": "dead"})
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < outbound.MaxAttempts; attempt++ {
		if err := events.DeliverDue(ctx, 10); err == nil {
			t.Fatalf("dead-letter attempt %d returned no error", attempt+1)
		}
		if attempt+1 < outbound.MaxAttempts {
			f.Exec(t, ctx, `UPDATE outbound_deliveries SET next_attempt_at=now() WHERE org_id=$1::uuid AND id=$2::uuid`, org, deadDelivery)
		}
	}
	aiSession, err := web.CreateSession(ctx, account, "https://analytics.example.test")
	if err != nil {
		t.Fatal(err)
	}
	aiInbound, _, err := web.PostMessage(ctx, aiSession.Token, "https://analytics.example.test", ids.New(), "AI answer please")
	if err != nil {
		t.Fatal(err)
	}
	publish(aiSession, aiInbound, true, "", "")
	teamSession, err := web.CreateSession(ctx, account, "https://analytics.example.test")
	if err != nil {
		t.Fatal(err)
	}
	teamInbound, _, err := web.PostMessage(ctx, teamSession.Token, "https://analytics.example.test", ids.New(), "Teammate answer please")
	if err != nil {
		t.Fatal(err)
	}
	knownSession, err := web.CreateSession(ctx, account, "https://analytics.example.test")
	if err != nil {
		t.Fatal(err)
	}
	knownInbound, _, err := web.PostMessage(ctx, knownSession.Token, "https://analytics.example.test", ids.New(), "When are you open?")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handling.ApplyKnownAnswers(ctx, f.DB.Querier(), f.DB, replies, 10); err != nil {
		t.Fatal(err)
	}
	var knownDraft string
	if err := f.DB.Querier().QueryRow(ctx, `SELECT id::text FROM drafts WHERE org_id=$1::uuid AND source_message_id=$2::uuid`, org, knownInbound.ID).Scan(&knownDraft); err != nil {
		t.Fatal(err)
	}
	publish(knownSession, knownInbound, false, actor, knownDraft)
	knowledgeRepo, err := knowledge.NewPostgresRepository(f.DB.Querier(), f.DB)
	if err != nil {
		t.Fatal(err)
	}
	if err := knowledgeRepo.RecordUnanswered(ctx, org, handoffSession.ConversationID, "What is the answer?"); err != nil {
		t.Fatal(err)
	}
	var question string
	if err := f.DB.Querier().QueryRow(ctx, `SELECT id::text FROM knowledge_unanswered_questions WHERE org_id=$1::uuid`, org).Scan(&question); err != nil {
		t.Fatal(err)
	}
	if _, err := knowledgeRepo.ResolveUnanswered(ctx, org, question, actor, "The saved answer"); err != nil {
		t.Fatal(err)
	}
	leadRepo, err := leads.NewPostgresRepository(f.DB.Querier(), f.DB, events)
	if err != nil {
		t.Fatal(err)
	}
	leadService, err := leads.NewService(leadRepo)
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(-time.Hour)
	if _, err := leadService.Create(ctx, org, actor, leads.CreateInput{Title: "Missed follow-up", Currency: "USD", ConversationID: handoffSession.ConversationID, FollowUpAt: &due}); err != nil {
		t.Fatal(err)
	}
	completedDue := time.Now().Add(time.Hour)
	if _, err := leadService.Create(ctx, org, actor, leads.CreateInput{Title: "Completed follow-up", Currency: "USD", ConversationID: teamSession.ConversationID, FollowUpAt: &completedDue}); err != nil {
		t.Fatal(err)
	}
	publish(teamSession, teamInbound, false, actor, "")
	repository, err := NewPostgresRepository(f.DB.Querier())
	if err != nil {
		t.Fatal(err)
	}
	report, err := repository.Load(ctx, org, 30)
	if err != nil {
		t.Fatal(err)
	}
	assertPilotMeasuresReconcile(t, f, org, report)
}
