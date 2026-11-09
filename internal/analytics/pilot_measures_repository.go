package analytics

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

// loadPilotMeasures reads persisted operational records; each query is tenant scoped and uses
// the source record's event time for the selected cohort.
func (r *PostgresRepository) loadPilotMeasures(ctx context.Context, org string, days int, report *Report) error {
	if err := r.loadHandledBy(ctx, org, days, &report.HandledBy); err != nil {
		return err
	}
	if err := r.loadHandoffs(ctx, org, days, &report.Handoffs); err != nil {
		return err
	}
	if err := r.loadKnowledgeGaps(ctx, org, days, &report.KnowledgeGaps); err != nil {
		return err
	}
	if err := r.loadOutbound(ctx, org, days, &report.Outbound); err != nil {
		return err
	}
	if err := r.loadContactCapture(ctx, org, days, &report.ContactCapture); err != nil {
		return err
	}
	if err := r.loadFollowUp(ctx, org, days, &report.FollowUp); err != nil {
		return err
	}
	return r.loadChannelHealth(ctx, org, days, &report.ChannelHealth)
}

func (r *PostgresRepository) loadHandledBy(ctx context.Context, org string, days int, stats *HandledByStats) error {
	err := r.q.QueryRow(ctx, `WITH inbound AS (
		SELECT DISTINCT ON (conversation_id) conversation_id,received_at FROM messages
		WHERE org_id=$1::uuid AND direction='inbound' AND received_at>=now()-make_interval(days=>$2)
		ORDER BY conversation_id,received_at,id
	), outcomes AS (
		SELECT i.conversation_id,
			(SELECT d.source FROM messages o JOIN drafts d ON d.org_id=o.org_id AND d.sent_message_id=o.id
			 WHERE o.org_id=$1::uuid AND o.conversation_id=i.conversation_id AND o.direction='outbound' AND o.delivery_status IN ('submitted','accepted_by_provider','delivered','read') AND o.sent_at>=i.received_at
			 ORDER BY o.sent_at,o.id LIMIT 1) AS draft_source,
			(SELECT d.reply_intent FROM messages o JOIN drafts d ON d.org_id=o.org_id AND d.sent_message_id=o.id
			 WHERE o.org_id=$1::uuid AND o.conversation_id=i.conversation_id AND o.direction='outbound' AND o.delivery_status IN ('submitted','accepted_by_provider','delivered','read') AND o.sent_at>=i.received_at
			 ORDER BY o.sent_at,o.id LIMIT 1) AS draft_intent,
			(SELECT o.ai_generated FROM messages o WHERE o.org_id=$1::uuid AND o.conversation_id=i.conversation_id AND o.direction='outbound' AND o.delivery_status IN ('submitted','accepted_by_provider','delivered','read') AND o.sent_at>=i.received_at ORDER BY o.sent_at,o.id LIMIT 1) AS ai_generated,
			(SELECT min(a.created_at) FROM conversation_activity_events a WHERE a.org_id=$1::uuid AND a.conversation_id=i.conversation_id AND a.kind='teammate_replied' AND a.created_at>=i.received_at) AS teammate_at,
			(SELECT min(e.created_at) FROM conversation_escalations e WHERE e.org_id=$1::uuid AND e.conversation_id=i.conversation_id AND e.created_at>=i.received_at) AS handoff_at,
			(SELECT min(o.sent_at) FROM messages o WHERE o.org_id=$1::uuid AND o.conversation_id=i.conversation_id AND o.direction='outbound' AND o.delivery_status IN ('submitted','accepted_by_provider','delivered','read') AND o.sent_at>=i.received_at) AS reply_at
		FROM inbound i
	), classified AS (
		SELECT *,CASE
			WHEN draft_source='known_answer' THEN 'known_answer'
			WHEN (draft_intent='team_followup' OR (handoff_at IS NOT NULL AND (reply_at IS NULL OR handoff_at<=reply_at))) AND teammate_at IS NULL THEN 'handed_off'
			WHEN draft_source='agent' OR (COALESCE(ai_generated,false) AND draft_intent IS DISTINCT FROM 'team_followup') THEN 'agent'
			WHEN teammate_at IS NOT NULL THEN 'teammate'
			ELSE 'no_reply' END AS outcome FROM outcomes
	)
	SELECT count(*) FILTER (WHERE outcome='known_answer')::int,count(*) FILTER (WHERE outcome='agent')::int,
		count(*) FILTER (WHERE outcome='teammate')::int,count(*) FILTER (WHERE outcome='handed_off')::int,
		count(*) FILTER (WHERE outcome='no_reply')::int FROM classified`, org, days).
		Scan(&stats.KnownAnswer, &stats.Agent, &stats.Teammate, &stats.HandedOff, &stats.NoReply)
	if err != nil {
		return fmt.Errorf("analytics: count handling outcomes: %w", err)
	}
	return nil
}

func (r *PostgresRepository) loadHandoffs(ctx context.Context, org string, days int, stats *HandoffStats) error {
	var median pgtype.Float8
	err := r.q.QueryRow(ctx, `WITH handoffs AS (
		SELECT e.conversation_id,e.created_at FROM conversation_escalations e
		WHERE e.org_id=$1::uuid AND e.created_at>=now()-make_interval(days=>$2)
	), reply_times AS (
		SELECT EXTRACT(EPOCH FROM (reply.created_at-h.created_at))/60 AS minutes
		FROM handoffs h JOIN LATERAL (SELECT a.created_at FROM conversation_activity_events a
			WHERE a.org_id=$1::uuid AND a.conversation_id=h.conversation_id AND a.kind='teammate_replied' AND a.created_at>=h.created_at
			ORDER BY a.created_at,a.id LIMIT 1) reply ON true
	)
	SELECT (SELECT count(*)::int FROM handoffs), (SELECT percentile_cont(0.5) WITHIN GROUP(ORDER BY minutes)::float8 FROM reply_times)`, org, days).Scan(&stats.Count, &median)
	if err != nil {
		return fmt.Errorf("analytics: calculate handoff response time: %w", err)
	}
	if median.Valid {
		stats.MedianReplyMinutes = &median.Float64
	}
	return nil
}

func (r *PostgresRepository) loadKnowledgeGaps(ctx context.Context, org string, days int, stats *KnowledgeGapStats) error {
	err := r.q.QueryRow(ctx, `SELECT count(*) FILTER(WHERE dismissed_at IS NULL)::int,count(*) FILTER(WHERE dismissed_at IS NOT NULL)::int
		FROM knowledge_unanswered_questions WHERE org_id=$1::uuid AND created_at>=now()-make_interval(days=>$2)`, org, days).Scan(&stats.Open, &stats.Resolved)
	if err != nil {
		return fmt.Errorf("analytics: count unanswered questions: %w", err)
	}
	return nil
}

func (r *PostgresRepository) loadOutbound(ctx context.Context, org string, days int, stats *OutboundStats) error {
	err := r.q.QueryRow(ctx, `SELECT count(*) FILTER(WHERE state='confirmed')::int,
		count(*) FILTER(WHERE state='failed' AND attempt_count<5)::int,
		count(*) FILTER(WHERE state='failed' AND attempt_count=5)::int
		FROM outbound_deliveries WHERE org_id=$1::uuid AND requested_at>=now()-make_interval(days=>$2)`, org, days).
		Scan(&stats.Confirmed, &stats.Failed, &stats.Dead)
	if err != nil {
		return fmt.Errorf("analytics: count outbound webhook outcomes: %w", err)
	}
	return nil
}

func (r *PostgresRepository) loadContactCapture(ctx context.Context, org string, days int, stats *ContactCaptureStats) error {
	err := r.q.QueryRow(ctx, `SELECT count(*)::int,count(*) FILTER(WHERE v.contact_capture_status='answered')::int,count(*) FILTER(WHERE v.contact_capture_status='skipped')::int
		FROM website_visitors v JOIN messages m ON m.id=v.contact_capture_message_id
		WHERE v.org_id=$1::uuid AND m.created_at>=now()-make_interval(days=>$2)
		AND v.contact_capture_status IN ('requested','answered','skipped')`, org, days).Scan(&stats.Shown, &stats.Answered, &stats.Skipped)
	if err != nil {
		return fmt.Errorf("analytics: count contact capture requests: %w", err)
	}
	return nil
}

func (r *PostgresRepository) loadFollowUp(ctx context.Context, org string, days int, stats *FollowUpStats) error {
	err := r.q.QueryRow(ctx, `WITH followups AS (
		SELECT l.follow_up_at AS due_at,l.created_at AS started_at,l.conversation_id
		FROM leads l WHERE l.org_id=$1::uuid AND l.follow_up_at IS NOT NULL AND l.created_at>=now()-make_interval(days=>$2)
		UNION ALL
		SELECT e.sla_due_at,e.created_at,e.conversation_id FROM conversation_escalations e
		WHERE e.org_id=$1::uuid AND e.sla_due_at IS NOT NULL AND e.created_at>=now()-make_interval(days=>$2)
	), evaluated AS (
		SELECT f.due_at,EXISTS(SELECT 1 FROM conversation_activity_events a WHERE a.org_id=$1::uuid AND a.conversation_id=f.conversation_id AND a.kind='teammate_replied' AND a.created_at>=f.started_at AND a.created_at<=f.due_at) AS on_time
		FROM followups f
	)
	SELECT count(*) FILTER(WHERE on_time)::int,count(*) FILTER(WHERE NOT on_time AND due_at<=now())::int FROM evaluated`, org, days).Scan(&stats.Completed, &stats.Missed)
	if err != nil {
		return fmt.Errorf("analytics: calculate follow-up completion: %w", err)
	}
	return nil
}

func (r *PostgresRepository) loadChannelHealth(ctx context.Context, org string, days int, result *[]ChannelHealth) error {
	rows, err := r.q.Query(ctx, `SELECT a.channel,
		(SELECT max(m.received_at) FROM messages m WHERE m.org_id=a.org_id AND m.channel=a.channel AND m.direction='inbound'),
		(SELECT count(*)::int FROM messages m WHERE m.org_id=a.org_id AND m.channel=a.channel AND m.direction='outbound' AND m.sent_at>=now()-make_interval(days=>$2) AND m.delivery_status IN ('failed','unknown'))
		FROM channel_accounts a WHERE a.org_id=$1::uuid GROUP BY a.org_id,a.channel ORDER BY a.channel`, org, days)
	if err != nil {
		return fmt.Errorf("analytics: load channel health: %w", err)
	}
	defer rows.Close()
	*result = make([]ChannelHealth, 0)
	for rows.Next() {
		var item ChannelHealth
		if err := rows.Scan(&item.Channel, &item.LastInboundAt, &item.FailedOrUnknown); err != nil {
			return fmt.Errorf("analytics: scan channel health: %w", err)
		}
		*result = append(*result, item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("analytics: read channel health: %w", err)
	}
	return nil
}
