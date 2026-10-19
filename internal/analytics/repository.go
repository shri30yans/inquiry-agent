// Package analytics owns the read model used by the workspace analytics page.
package analytics

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// Repository loads the persisted facts used to build one analytics report.
type Repository interface {
	Load(ctx context.Context, org string, days int) (Report, error)
}

// Service assembles the analytics read model from persisted facts.
type Service struct{ repository Repository }

// NewService constructs the analytics service.
func NewService(repository Repository) (*Service, error) {
	if repository == nil {
		return nil, errors.New("analytics: repository is required")
	}
	return &Service{repository: repository}, nil
}

// Report returns one workspace analytics snapshot and its derived rates.
func (s *Service) Report(ctx context.Context, org string, days int) (Report, error) {
	report, err := s.repository.Load(ctx, org, days)
	if err != nil {
		return Report{}, err
	}
	reviewedDrafts := report.Drafts.Sent + report.Drafts.Rejected
	if reviewedDrafts > 0 {
		rate := float64(report.Drafts.Sent) / float64(reviewedDrafts) * 100
		report.Drafts.SendRatePercent = &rate
	}
	closedLeads := report.Leads.Won + report.Leads.Lost
	if closedLeads > 0 {
		rate := float64(report.Leads.Won) / float64(closedLeads) * 100
		report.Leads.WinRatePercent = &rate
	}
	return report, nil
}

// PostgresRepository reads a tenant-scoped analytics snapshot from PostgreSQL.
type PostgresRepository struct {
	q db.Querier
}

// NewPostgresRepository constructs the PostgreSQL-backed analytics repository.
func NewPostgresRepository(q db.Querier) (*PostgresRepository, error) {
	if q == nil {
		return nil, errors.New("analytics: postgres repository needs a querier")
	}
	return &PostgresRepository{q: q}, nil
}

// Report is the workspace analytics response for one reporting period.
type Report struct {
	PeriodDays     int                 `json:"period_days"`
	Conversations  ConversationStats   `json:"conversations"`
	Escalations    EscalationStats     `json:"escalations"`
	Drafts         DraftStats          `json:"drafts"`
	Leads          LeadStats           `json:"leads"`
	HandledBy      HandledByStats      `json:"handled_by"`
	Handoffs       HandoffStats        `json:"handoffs"`
	KnowledgeGaps  KnowledgeGapStats   `json:"knowledge_gaps"`
	Outbound       OutboundStats       `json:"outbound"`
	ContactCapture ContactCaptureStats `json:"contact_capture"`
	FollowUp       FollowUpStats       `json:"follow_up"`
	ChannelHealth  []ChannelHealth     `json:"channel_health"`
}

// HandledByStats counts inbound conversations by the first persisted handling outcome in the period.
type HandledByStats struct {
	KnownAnswer int `json:"known_answer"`
	Agent       int `json:"agent"`
	Teammate    int `json:"teammate"`
	HandedOff   int `json:"handed_off"`
	NoReply     int `json:"no_reply"`
}

// HandoffStats counts handoffs and the median wait for a teammate reply among replied handoffs.
type HandoffStats struct {
	Count              int      `json:"count"`
	MedianReplyMinutes *float64 `json:"median_reply_minutes"`
}

// KnowledgeGapStats distinguishes active unanswered questions from dismissed/resolved questions.
type KnowledgeGapStats struct {
	Open     int `json:"open"`
	Resolved int `json:"resolved"`
}

// OutboundStats counts webhook deliveries by terminal outcome in the period.
type OutboundStats struct {
	Confirmed int `json:"confirmed"`
	Failed    int `json:"failed"`
	Dead      int `json:"dead"`
}

// ContactCaptureStats counts website contact request messages and their persisted outcomes.
type ContactCaptureStats struct {
	Shown    int `json:"shown"`
	Answered int `json:"answered"`
	Skipped  int `json:"skipped"`
}

// FollowUpStats counts due leads and handoffs completed on time or missed after their due time.
type FollowUpStats struct {
	Completed int `json:"completed"`
	Missed    int `json:"missed"`
}

// ChannelHealth reports the all-time last inbound and period outbound delivery failures per channel.
type ChannelHealth struct {
	Channel         string     `json:"channel"`
	LastInboundAt   *time.Time `json:"last_inbound_at"`
	FailedOrUnknown int        `json:"failed_or_unknown"`
}

// ConversationStats summarizes inbox volume and response times.
type ConversationStats struct {
	Active                      int            `json:"active"`
	Open                        int            `json:"open"`
	NeedsAttention              int            `json:"needs_attention"`
	Unassigned                  int            `json:"unassigned"`
	InboundMessages             int            `json:"inbound_messages"`
	InboundByChannel            map[string]int `json:"inbound_by_channel"`
	Resolved                    int            `json:"resolved"`
	AverageFirstResponseMinutes *float64       `json:"average_first_response_minutes"`
	AverageResolutionHours      *float64       `json:"average_resolution_hours"`
}

// EscalationStats summarizes SLA escalation activity.
type EscalationStats struct {
	Created    int `json:"created"`
	MissedSLAs int `json:"missed_slas"`
}

// DraftStats summarizes assistant draft outcomes.
type DraftStats struct {
	Created         int      `json:"created"`
	Sent            int      `json:"sent"`
	Edited          int      `json:"edited"`
	Rejected        int      `json:"rejected"`
	SendRatePercent *float64 `json:"send_rate_percent"`
}

// LeadStats summarizes pipeline outcomes.
type LeadStats struct {
	Created        int      `json:"created"`
	Won            int      `json:"won"`
	Lost           int      `json:"lost"`
	WinRatePercent *float64 `json:"win_rate_percent"`
}

// Load reads one tenant-scoped analytics snapshot from PostgreSQL.
func (r *PostgresRepository) Load(ctx context.Context, org string, days int) (Report, error) {
	report := Report{
		PeriodDays: days,
		Conversations: ConversationStats{
			InboundByChannel: make(map[string]int),
		},
	}

	if err := r.q.QueryRow(ctx, `SELECT count(*) FILTER(WHERE status NOT IN ('resolved','archived'))::int,count(*) FILTER(WHERE status='open')::int,count(*) FILTER(WHERE status='needs_attention')::int,count(*) FILTER(WHERE status NOT IN ('resolved','archived') AND assignee_user_id IS NULL)::int FROM conversations WHERE org_id=$1::uuid`, org).Scan(&report.Conversations.Active, &report.Conversations.Open, &report.Conversations.NeedsAttention, &report.Conversations.Unassigned); err != nil {
		return Report{}, fmt.Errorf("analytics: count conversations: %w", err)
	}
	if err := r.q.QueryRow(ctx, `SELECT count(*)::int FROM messages WHERE org_id=$1::uuid AND direction='inbound' AND received_at>=now()-make_interval(days=>$2)`, org, days).Scan(&report.Conversations.InboundMessages); err != nil {
		return Report{}, fmt.Errorf("analytics: count inbound messages: %w", err)
	}
	if err := r.q.QueryRow(ctx, `WITH first_inbound AS (SELECT DISTINCT ON(conversation_id) conversation_id,received_at FROM messages WHERE org_id=$1::uuid AND direction='inbound' AND received_at>=now()-make_interval(days=>$2) ORDER BY conversation_id,received_at),first_reply AS (SELECT i.conversation_id,EXTRACT(EPOCH FROM (o.sent_at-i.received_at))/60 AS minutes FROM first_inbound i JOIN LATERAL(SELECT sent_at FROM messages o WHERE o.org_id=$1::uuid AND o.conversation_id=i.conversation_id AND o.direction='outbound' AND o.sent_at>=i.received_at ORDER BY o.sent_at LIMIT 1)o ON true) SELECT avg(minutes)::float8 FROM first_reply`, org, days).Scan(&report.Conversations.AverageFirstResponseMinutes); err != nil {
		return Report{}, fmt.Errorf("analytics: calculate first response time: %w", err)
	}
	if err := r.q.QueryRow(ctx, `SELECT count(*)::int,avg(EXTRACT(EPOCH FROM(resolved_at-COALESCE(first_inbound_at,created_at)))/3600)::float8 FROM conversations WHERE org_id=$1::uuid AND status='resolved' AND resolved_at>=now()-make_interval(days=>$2) AND resolved_at>=COALESCE(first_inbound_at,created_at)`, org, days).Scan(&report.Conversations.Resolved, &report.Conversations.AverageResolutionHours); err != nil {
		return Report{}, fmt.Errorf("analytics: calculate resolution time: %w", err)
	}
	if err := r.q.QueryRow(ctx, `SELECT count(*)::int,count(*) FILTER(WHERE e.sla_due_at<now() AND c.status NOT IN ('resolved','archived'))::int FROM conversation_escalations e JOIN conversations c ON c.id=e.conversation_id AND c.org_id=e.org_id WHERE e.org_id=$1::uuid AND e.created_at>=now()-make_interval(days=>$2)`, org, days).Scan(&report.Escalations.Created, &report.Escalations.MissedSLAs); err != nil {
		return Report{}, fmt.Errorf("analytics: count escalations: %w", err)
	}
	if err := r.q.QueryRow(ctx, `SELECT count(*) FILTER(WHERE status='sent')::int,count(*) FILTER(WHERE status='rejected')::int,count(*) FILTER(WHERE status='edited')::int,count(*)::int FROM drafts WHERE org_id=$1::uuid AND source IN ('agent','agent_edited_by_human') AND created_at>=now()-make_interval(days=>$2)`, org, days).Scan(&report.Drafts.Sent, &report.Drafts.Rejected, &report.Drafts.Edited, &report.Drafts.Created); err != nil {
		return Report{}, fmt.Errorf("analytics: count drafts: %w", err)
	}
	if err := r.q.QueryRow(ctx, `SELECT count(*) FILTER(WHERE created_at>=now()-make_interval(days=>$2))::int,count(*) FILTER(WHERE stage='won' AND closed_at>=now()-make_interval(days=>$2))::int,count(*) FILTER(WHERE stage='lost' AND closed_at>=now()-make_interval(days=>$2))::int FROM leads WHERE org_id=$1::uuid`, org, days).Scan(&report.Leads.Created, &report.Leads.Won, &report.Leads.Lost); err != nil {
		return Report{}, fmt.Errorf("analytics: count leads: %w", err)
	}
	rows, err := r.q.Query(ctx, `SELECT channel,count(*)::int FROM messages WHERE org_id=$1::uuid AND direction='inbound' AND received_at>=now()-make_interval(days=>$2) GROUP BY channel`, org, days)
	if err != nil {
		return Report{}, fmt.Errorf("analytics: count messages by channel: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var channel string
		var count int
		if err := rows.Scan(&channel, &count); err != nil {
			return Report{}, fmt.Errorf("analytics: scan channel count: %w", err)
		}
		report.Conversations.InboundByChannel[channel] = count
	}
	if err := rows.Err(); err != nil {
		return Report{}, fmt.Errorf("analytics: read channel counts: %w", err)
	}
	if err := r.loadPilotMeasures(ctx, org, days, &report); err != nil {
		return Report{}, err
	}

	return report, nil
}
