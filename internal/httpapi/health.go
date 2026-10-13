package httpapi

import (
	"net/http"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/assistant"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
)

// Workspace health is the current list of things that failed and need a
// person: automation runs, replies whose delivery is uncertain, mailboxes that
// cannot sync, and messages the assistant gave up drafting. It answers
// "what is broken right now", unlike /analytics which summarizes a period.

type workspaceHealth struct {
	FailedAutomationRuns []failedRun      `json:"failed_automation_runs"`
	UncertainReplies     []uncertainReply `json:"uncertain_replies"`
	MailboxSyncProblems  []syncProblem    `json:"mailbox_sync_problems"`
	DraftsNotGenerated   int              `json:"drafts_not_generated"`
}

type failedRun struct {
	RunID          string    `json:"run_id"`
	WorkflowID     string    `json:"workflow_id"`
	WorkflowName   string    `json:"workflow_name"`
	ConversationID *string   `json:"conversation_id"`
	Error          string    `json:"error"`
	StartedAt      time.Time `json:"started_at"`
}

type uncertainReply struct {
	MessageID      string    `json:"message_id"`
	ConversationID string    `json:"conversation_id"`
	SentAt         time.Time `json:"sent_at"`
}

type syncProblem struct {
	AccountID           string     `json:"account_id"`
	Address             string     `json:"address"`
	Status              string     `json:"status"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastAttemptAt       *time.Time `json:"last_attempt_at"`
	Detail              string     `json:"detail"`
}

// healthListLimit caps each list; the counts that matter are small by nature
// and the UI links to where each item is handled.
const healthListLimit = 20

func (s *Server) workspaceHealth(w http.ResponseWriter, r *http.Request, org string) {
	if !s.requireAction(w, r, org, identity.ActionInboxRead) {
		return
	}
	out := workspaceHealth{FailedAutomationRuns: []failedRun{}, UncertainReplies: []uncertainReply{}, MailboxSyncProblems: []syncProblem{}}
	ctx := r.Context()

	runs, err := s.q.Query(ctx, `
		SELECT wr.id::text, w.id::text, w.name, wr.conversation_id::text, COALESCE(wr.error_detail, ''), wr.started_at
		FROM workflow_runs wr JOIN workflows w ON w.id = wr.workflow_id AND w.org_id = wr.org_id
		WHERE wr.org_id = $1::uuid AND wr.status = 'failed' AND wr.mode IN ('live','retry')
		  AND wr.started_at >= now() - interval '7 days'
		  AND NOT EXISTS (SELECT 1 FROM workflow_runs retry WHERE retry.retry_of_run_id = wr.id)
		ORDER BY wr.started_at DESC LIMIT $2`, org, healthListLimit)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for runs.Next() {
		var item failedRun
		if err := runs.Scan(&item.RunID, &item.WorkflowID, &item.WorkflowName, &item.ConversationID, &item.Error, &item.StartedAt); err != nil {
			runs.Close()
			s.serverError(w, r, err)
			return
		}
		out.FailedAutomationRuns = append(out.FailedAutomationRuns, item)
	}
	runs.Close()
	if err := runs.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}

	replies, err := s.q.Query(ctx, `
		SELECT id::text, conversation_id::text, sent_at FROM messages
		WHERE org_id = $1::uuid AND direction = 'outbound' AND reconcile_required
		ORDER BY sent_at DESC LIMIT $2`, org, healthListLimit)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for replies.Next() {
		var item uncertainReply
		if err := replies.Scan(&item.MessageID, &item.ConversationID, &item.SentAt); err != nil {
			replies.Close()
			s.serverError(w, r, err)
			return
		}
		out.UncertainReplies = append(out.UncertainReplies, item)
	}
	replies.Close()
	if err := replies.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}

	syncs, err := s.q.Query(ctx, `
		SELECT a.id::text, a.from_address::text, p.status, p.consecutive_failures, p.last_attempt_at, COALESCE(p.detail, '')
		FROM provider_sync_state p JOIN channel_accounts a ON a.id = p.account_id AND a.org_id = p.org_id
		WHERE p.org_id = $1::uuid AND p.status IN ('degraded','error') AND a.status = 'active'
		ORDER BY p.consecutive_failures DESC LIMIT $2`, org, healthListLimit)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for syncs.Next() {
		var item syncProblem
		if err := syncs.Scan(&item.AccountID, &item.Address, &item.Status, &item.ConsecutiveFailures, &item.LastAttemptAt, &item.Detail); err != nil {
			syncs.Close()
			s.serverError(w, r, err)
			return
		}
		out.MailboxSyncProblems = append(out.MailboxSyncProblems, item)
	}
	syncs.Close()
	if err := syncs.Err(); err != nil {
		s.serverError(w, r, err)
		return
	}

	if err := s.q.QueryRow(ctx, `
		SELECT count(*)::int FROM assistant_draft_attempts f
		JOIN messages m ON m.id = f.source_message_id
		JOIN conversations c ON c.id = m.conversation_id
		WHERE f.org_id = $1::uuid AND f.attempts >= $2 AND c.status NOT IN ('resolved','archived')`, org, assistant.MaxDraftAttempts).Scan(&out.DraftsNotGenerated); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
