//go:build integration

package analytics

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
)

func assertPilotMeasuresReconcile(t *testing.T, f *dbtest.Fixture, org string, report Report) {
	t.Helper()
	ctx := context.Background()
	assertSourceCount(t, f, ctx, report.HandledBy.HandedOff, `SELECT count(*)::int FROM conversations c WHERE c.org_id=$1::uuid AND EXISTS(SELECT 1 FROM conversation_escalations e WHERE e.org_id=c.org_id AND e.conversation_id=c.id) AND NOT EXISTS(SELECT 1 FROM conversation_activity_events a WHERE a.org_id=c.org_id AND a.conversation_id=c.id AND a.kind='teammate_replied')`, org)
	assertSourceCount(t, f, ctx, report.HandledBy.KnownAnswer, `SELECT count(DISTINCT sent_message_id)::int FROM drafts WHERE org_id=$1::uuid AND source='known_answer' AND sent_message_id IS NOT NULL`, org)
	assertSourceCount(t, f, ctx, report.HandledBy.Agent, `SELECT count(DISTINCT conversation_id)::int FROM messages WHERE org_id=$1::uuid AND direction='outbound' AND ai_generated`, org)
	assertSourceCount(t, f, ctx, report.HandledBy.Teammate, `SELECT count(DISTINCT a.conversation_id)::int FROM conversation_activity_events a WHERE a.org_id=$1::uuid AND a.kind='teammate_replied' AND NOT EXISTS(SELECT 1 FROM drafts d WHERE d.org_id=a.org_id AND d.conversation_id=a.conversation_id AND d.source='known_answer') AND NOT EXISTS(SELECT 1 FROM messages m WHERE m.org_id=a.org_id AND m.conversation_id=a.conversation_id AND m.direction='outbound' AND m.ai_generated)`, org)
	assertSourceCount(t, f, ctx, report.HandledBy.NoReply, `SELECT count(DISTINCT i.conversation_id)::int FROM messages i WHERE i.org_id=$1::uuid AND i.direction='inbound' AND NOT EXISTS(SELECT 1 FROM messages o WHERE o.org_id=i.org_id AND o.conversation_id=i.conversation_id AND o.direction='outbound' AND o.delivery_status IN ('submitted','accepted_by_provider','delivered','read')) AND NOT EXISTS(SELECT 1 FROM conversation_escalations e WHERE e.org_id=i.org_id AND e.conversation_id=i.conversation_id)`, org)
	assertSourceCount(t, f, ctx, report.Handoffs.Count, `SELECT count(*)::int FROM conversation_escalations WHERE org_id=$1::uuid`, org)
	assertSourceCount(t, f, ctx, report.KnowledgeGaps.Open, `SELECT count(*)::int FROM knowledge_unanswered_questions WHERE org_id=$1::uuid AND dismissed_at IS NULL`, org)
	assertSourceCount(t, f, ctx, report.KnowledgeGaps.Resolved, `SELECT count(*)::int FROM knowledge_unanswered_questions WHERE org_id=$1::uuid AND dismissed_at IS NOT NULL`, org)
	assertSourceCount(t, f, ctx, report.Outbound.Confirmed, `SELECT count(*)::int FROM outbound_deliveries WHERE org_id=$1::uuid AND state='confirmed'`, org)
	assertSourceCount(t, f, ctx, report.Outbound.Failed, `SELECT count(*)::int FROM outbound_deliveries WHERE org_id=$1::uuid AND state='failed' AND attempt_count<5`, org)
	assertSourceCount(t, f, ctx, report.Outbound.Dead, `SELECT count(*)::int FROM outbound_deliveries WHERE org_id=$1::uuid AND state='failed' AND attempt_count=5`, org)
	assertSourceCount(t, f, ctx, report.ContactCapture.Shown, `SELECT count(*)::int FROM website_visitors WHERE org_id=$1::uuid AND contact_capture_status IN ('requested','answered','skipped')`, org)
	assertSourceCount(t, f, ctx, report.ContactCapture.Answered, `SELECT count(*)::int FROM website_visitors WHERE org_id=$1::uuid AND contact_capture_status='answered'`, org)
	assertSourceCount(t, f, ctx, report.ContactCapture.Skipped, `SELECT count(*)::int FROM website_visitors WHERE org_id=$1::uuid AND contact_capture_status='skipped'`, org)
	assertSourceCount(t, f, ctx, report.FollowUp.Missed, `SELECT count(*)::int FROM leads WHERE org_id=$1::uuid AND follow_up_at<=now()`, org)
	assertSourceCount(t, f, ctx, report.FollowUp.Completed, `SELECT ((SELECT count(*) FROM leads l WHERE l.org_id=$1::uuid AND EXISTS(SELECT 1 FROM conversation_activity_events a WHERE a.org_id=l.org_id AND a.conversation_id=l.conversation_id AND a.kind='teammate_replied' AND a.created_at>=l.created_at AND a.created_at<=l.follow_up_at))+(SELECT count(*) FROM conversation_escalations e WHERE e.org_id=$1::uuid AND e.sla_due_at IS NOT NULL AND EXISTS(SELECT 1 FROM conversation_activity_events a WHERE a.org_id=e.org_id AND a.conversation_id=e.conversation_id AND a.kind='teammate_replied' AND a.created_at>=e.created_at AND a.created_at<=e.sla_due_at)))::int`, org)
	if report.HandledBy.KnownAnswer+report.HandledBy.Agent+report.HandledBy.Teammate+report.HandledBy.HandedOff+report.HandledBy.NoReply != report.Conversations.InboundMessages {
		t.Fatalf("handled-by split does not partition inbound conversations: %+v inbound=%d", report.HandledBy, report.Conversations.InboundMessages)
	}
	var last time.Time
	if err := f.DB.Querier().QueryRow(ctx, `SELECT max(received_at) FROM messages WHERE org_id=$1::uuid AND direction='inbound' AND channel='website'`, org).Scan(&last); err != nil {
		t.Fatal(err)
	}
	if len(report.ChannelHealth) != 1 || report.ChannelHealth[0].LastInboundAt == nil || !report.ChannelHealth[0].LastInboundAt.Equal(last) {
		t.Fatalf("channel health does not match inbound message rows: %+v", report.ChannelHealth)
	}
	assertSourceCount(t, f, ctx, report.ChannelHealth[0].FailedOrUnknown, `SELECT count(*)::int FROM messages WHERE org_id=$1::uuid AND direction='outbound' AND delivery_status IN ('failed','unknown') AND sent_at>=now()-interval '30 days'`, org)
	var sourceMedian float64
	if err := f.DB.Querier().QueryRow(ctx, `WITH replied AS (SELECT EXTRACT(EPOCH FROM(a.created_at-e.created_at))/60 AS minutes FROM conversation_escalations e JOIN LATERAL(SELECT created_at FROM conversation_activity_events a WHERE a.org_id=e.org_id AND a.conversation_id=e.conversation_id AND a.kind='teammate_replied' AND a.created_at>=e.created_at ORDER BY a.created_at,a.id LIMIT 1)a ON true WHERE e.org_id=$1::uuid) SELECT percentile_cont(0.5) WITHIN GROUP(ORDER BY minutes)::float8 FROM replied`, org).Scan(&sourceMedian); err != nil {
		t.Fatal(err)
	}
	if report.Handoffs.MedianReplyMinutes == nil || *report.Handoffs.MedianReplyMinutes < 0 || sourceMedian < 0 || *report.Handoffs.MedianReplyMinutes-sourceMedian > 0.0001 || sourceMedian-*report.Handoffs.MedianReplyMinutes > 0.0001 {
		t.Fatalf("handoff median=%v, independently derived source median=%f", report.Handoffs.MedianReplyMinutes, sourceMedian)
	}
}

func assertSourceCount(t *testing.T, f *dbtest.Fixture, ctx context.Context, got int, query, org string) {
	t.Helper()
	var source int
	if err := f.DB.Querier().QueryRow(ctx, query, org).Scan(&source); err != nil {
		t.Fatal(err)
	}
	if got != source {
		t.Fatalf("analytics count %d does not reconcile with source count %d", got, source)
	}
}

type analyticsWebhookDoer struct{ status int }

func (d analyticsWebhookDoer) Do(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: d.status, Body: http.NoBody, Header: make(http.Header)}, nil
}
