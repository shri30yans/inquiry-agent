package health

import (
	"context"
	"fmt"
)

func (r *PostgresRepository) Workspace(ctx context.Context, org string, limit, attempts int) (Workspace, error) {
	out := Workspace{FailedAutomationRuns: []FailedRun{}, UncertainReplies: []UncertainReply{}, MailboxSyncProblems: []SyncProblem{}}
	runs, err := r.q.Query(ctx, `SELECT wr.id::text,w.id::text,w.name,wr.conversation_id::text,COALESCE(wr.error_detail,''),wr.started_at FROM workflow_runs wr JOIN workflows w ON w.id=wr.workflow_id AND w.org_id=wr.org_id WHERE wr.org_id=$1::uuid AND wr.status='failed' AND wr.mode IN ('live','retry') AND wr.started_at>=now()-interval '7 days' AND NOT EXISTS(SELECT 1 FROM workflow_runs retry WHERE retry.retry_of_run_id=wr.id) ORDER BY wr.started_at DESC LIMIT $2`, org, limit)
	if err != nil {
		return Workspace{}, fmt.Errorf("health: query failed runs: %w", err)
	}
	for runs.Next() {
		var item FailedRun
		if err := runs.Scan(&item.RunID, &item.WorkflowID, &item.WorkflowName, &item.ConversationID, &item.Error, &item.StartedAt); err != nil {
			runs.Close()
			return Workspace{}, fmt.Errorf("health: scan failed run: %w", err)
		}
		out.FailedAutomationRuns = append(out.FailedAutomationRuns, item)
	}
	if err := runs.Err(); err != nil {
		runs.Close()
		return Workspace{}, fmt.Errorf("health: read failed runs: %w", err)
	}
	runs.Close()
	replies, err := r.q.Query(ctx, `SELECT id::text,conversation_id::text,sent_at FROM messages WHERE org_id=$1::uuid AND direction='outbound' AND reconcile_required ORDER BY sent_at DESC LIMIT $2`, org, limit)
	if err != nil {
		return Workspace{}, fmt.Errorf("health: query uncertain replies: %w", err)
	}
	for replies.Next() {
		var item UncertainReply
		if err := replies.Scan(&item.MessageID, &item.ConversationID, &item.SentAt); err != nil {
			replies.Close()
			return Workspace{}, fmt.Errorf("health: scan uncertain reply: %w", err)
		}
		out.UncertainReplies = append(out.UncertainReplies, item)
	}
	if err := replies.Err(); err != nil {
		replies.Close()
		return Workspace{}, fmt.Errorf("health: read uncertain replies: %w", err)
	}
	replies.Close()
	syncs, err := r.q.Query(ctx, `SELECT a.id::text,a.from_address::text,p.status,p.consecutive_failures,p.last_attempt_at,COALESCE(p.detail,'') FROM provider_sync_state p JOIN channel_accounts a ON a.id=p.account_id AND a.org_id=p.org_id WHERE p.org_id=$1::uuid AND p.status IN ('degraded','error') AND a.status='active' ORDER BY p.consecutive_failures DESC LIMIT $2`, org, limit)
	if err != nil {
		return Workspace{}, fmt.Errorf("health: query channel sync issues: %w", err)
	}
	for syncs.Next() {
		var item SyncProblem
		if err := syncs.Scan(&item.AccountID, &item.Address, &item.Status, &item.ConsecutiveFailures, &item.LastAttemptAt, &item.Detail); err != nil {
			syncs.Close()
			return Workspace{}, fmt.Errorf("health: scan channel sync issue: %w", err)
		}
		out.MailboxSyncProblems = append(out.MailboxSyncProblems, item)
	}
	if err := syncs.Err(); err != nil {
		syncs.Close()
		return Workspace{}, fmt.Errorf("health: read channel sync issues: %w", err)
	}
	syncs.Close()
	if err := r.q.QueryRow(ctx, `SELECT count(*)::int FROM assistant_draft_attempts f JOIN messages m ON m.id=f.source_message_id JOIN conversations c ON c.id=m.conversation_id WHERE f.org_id=$1::uuid AND f.attempts>=$2 AND c.status NOT IN ('resolved','archived')`, org, attempts).Scan(&out.DraftsNotGenerated); err != nil {
		return Workspace{}, fmt.Errorf("health: count draft failures: %w", err)
	}
	return out, nil
}
