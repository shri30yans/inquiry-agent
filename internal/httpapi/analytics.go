package httpapi

import (
	"net/http"
	"strconv"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (s *Server) analytics(w http.ResponseWriter, r *http.Request, org string) {
	days := 30
	if raw := r.URL.Query().Get("days"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || (value != 7 && value != 30 && value != 90) {
			writeError(w, 400, "days must be 7, 30, or 90")
			return
		}
		days = value
	}
	if ids.Validate(org) != nil {
		writeError(w, 400, "invalid workspace")
		return
	}
	var active, open, needsAttention, unassigned int
	var inboundCount, resolvedCount, escalationCount, missedSLAs int
	var avgFirstResponse, avgResolution *float64
	if err := s.q.QueryRow(r.Context(), `SELECT count(*) FILTER(WHERE status NOT IN ('resolved','archived'))::int,count(*) FILTER(WHERE status='open')::int,count(*) FILTER(WHERE status='needs_attention')::int,count(*) FILTER(WHERE status NOT IN ('resolved','archived') AND assignee_user_id IS NULL)::int FROM conversations WHERE org_id=$1::uuid`, org).Scan(&active, &open, &needsAttention, &unassigned); err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.q.QueryRow(r.Context(), `SELECT count(*)::int FROM messages WHERE org_id=$1::uuid AND direction='inbound' AND received_at>=now()-make_interval(days=>$2)`, org, days).Scan(&inboundCount); err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.q.QueryRow(r.Context(), `WITH first_inbound AS (SELECT DISTINCT ON(conversation_id) conversation_id,received_at FROM messages WHERE org_id=$1::uuid AND direction='inbound' AND received_at>=now()-make_interval(days=>$2) ORDER BY conversation_id,received_at),first_reply AS (SELECT i.conversation_id,EXTRACT(EPOCH FROM (o.sent_at-i.received_at))/60 AS minutes FROM first_inbound i JOIN LATERAL(SELECT sent_at FROM messages o WHERE o.org_id=$1::uuid AND o.conversation_id=i.conversation_id AND o.direction='outbound' AND o.sent_at>=i.received_at ORDER BY o.sent_at LIMIT 1)o ON true) SELECT avg(minutes)::float8 FROM first_reply`, org, days).Scan(&avgFirstResponse); err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.q.QueryRow(r.Context(), `SELECT count(*)::int,avg(EXTRACT(EPOCH FROM(resolved_at-COALESCE(first_inbound_at,created_at)))/3600)::float8 FROM conversations WHERE org_id=$1::uuid AND status='resolved' AND resolved_at>=now()-make_interval(days=>$2) AND resolved_at>=COALESCE(first_inbound_at,created_at)`, org, days).Scan(&resolvedCount, &avgResolution); err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.q.QueryRow(r.Context(), `SELECT count(*)::int,count(*) FILTER(WHERE e.sla_due_at<now() AND c.status NOT IN ('resolved','archived'))::int FROM conversation_escalations e JOIN conversations c ON c.id=e.conversation_id AND c.org_id=e.org_id WHERE e.org_id=$1::uuid AND e.created_at>=now()-make_interval(days=>$2)`, org, days).Scan(&escalationCount, &missedSLAs); err != nil {
		s.serverError(w, r, err)
		return
	}
	var draftsSent, draftsRejected, draftsEdited, draftsCreated int
	if err := s.q.QueryRow(r.Context(), `SELECT count(*) FILTER(WHERE status='sent')::int,count(*) FILTER(WHERE status='rejected')::int,count(*) FILTER(WHERE status='edited')::int,count(*)::int FROM drafts WHERE org_id=$1::uuid AND source IN ('agent','agent_edited_by_human') AND created_at>=now()-make_interval(days=>$2)`, org, days).Scan(&draftsSent, &draftsRejected, &draftsEdited, &draftsCreated); err != nil {
		s.serverError(w, r, err)
		return
	}
	var leadsCreated, leadsWon, leadsLost int
	if err := s.q.QueryRow(r.Context(), `SELECT count(*) FILTER(WHERE created_at>=now()-make_interval(days=>$2))::int,count(*) FILTER(WHERE stage='won' AND closed_at>=now()-make_interval(days=>$2))::int,count(*) FILTER(WHERE stage='lost' AND closed_at>=now()-make_interval(days=>$2))::int FROM leads WHERE org_id=$1::uuid`, org, days).Scan(&leadsCreated, &leadsWon, &leadsLost); err != nil {
		s.serverError(w, r, err)
		return
	}
	channelCounts := map[string]int{}
	rows, err := s.q.Query(r.Context(), `SELECT channel,count(*)::int FROM messages WHERE org_id=$1::uuid AND direction='inbound' AND received_at>=now()-make_interval(days=>$2) GROUP BY channel`, org, days)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for rows.Next() {
		var channel string
		var count int
		if err := rows.Scan(&channel, &count); err != nil {
			rows.Close()
			s.serverError(w, r, err)
			return
		}
		channelCounts[channel] = count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		s.serverError(w, r, err)
		return
	}
	rows.Close()
	var draftRate *float64
	reviewed := draftsSent + draftsRejected
	if reviewed > 0 {
		rate := float64(draftsSent) / float64(reviewed) * 100
		draftRate = &rate
	}
	var winRate *float64
	closedLeads := leadsWon + leadsLost
	if closedLeads > 0 {
		rate := float64(leadsWon) / float64(closedLeads) * 100
		winRate = &rate
	}
	writeJSON(w, 200, analyticsResponse{
		PeriodDays: days,
		Conversations: analyticsConversationStats{
			Active: active, Open: open, NeedsAttention: needsAttention, Unassigned: unassigned,
			InboundMessages: inboundCount, InboundByChannel: channelCounts, Resolved: resolvedCount,
			AverageFirstResponseMinutes: avgFirstResponse, AverageResolutionHours: avgResolution,
		},
		Escalations: analyticsEscalationStats{Created: escalationCount, MissedSLAs: missedSLAs},
		Drafts:      analyticsDraftStats{Created: draftsCreated, Sent: draftsSent, Edited: draftsEdited, Rejected: draftsRejected, SendRatePercent: draftRate},
		Leads:       analyticsLeadStats{Created: leadsCreated, Won: leadsWon, Lost: leadsLost, WinRatePercent: winRate},
	})
}
