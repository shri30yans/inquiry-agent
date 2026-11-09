package agents

import (
	"context"
	"errors"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

func (r *PostgresRepository) ContactForConversation(ctx context.Context, org, conversation string) (string, error) {
	var id string
	err := r.q.QueryRow(ctx, `SELECT customer_id::text FROM conversations WHERE org_id=$1::uuid AND id=$2::uuid AND customer_id IS NOT NULL`, org, conversation).Scan(&id)
	if db.IsNotFound(err) {
		return "", nil
	}
	return id, err
}

func (r *PostgresRepository) LeadForConversation(ctx context.Context, org, conversation string) (string, error) {
	var id string
	err := r.q.QueryRow(ctx, `SELECT id::text FROM leads WHERE org_id=$1::uuid AND conversation_id=$2::uuid AND stage NOT IN ('won','lost') ORDER BY created_at DESC,id DESC LIMIT 1`, org, conversation).Scan(&id)
	if db.IsNotFound(err) {
		return "", nil
	}
	return id, err
}

func (r *PostgresRepository) AuthorizeRuntimeTool(ctx context.Context, in runtime.ToolInvocation) error {
	var ok bool
	err := r.q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM organizations o WHERE o.id=$1::uuid AND o.status='active') AND CASE WHEN $2='assistant-runtime' THEN true ELSE EXISTS(SELECT 1 FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.user_id=$2::uuid AND m.status='active' AND u.status='active') END`, in.OrgID, in.ActorID).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("agents: runtime tool access denied")
	}
	if !in.Simulated && in.SourceMessageID != "" {
		current, err := r.CandidateCurrent(ctx, in.Candidate)
		if err != nil {
			return err
		}
		if !current {
			return errors.New("agents: inbound authority changed before tool execution")
		}
	}
	return nil
}

var _ runtime.RuntimeAuthorizer = (*PostgresRepository)(nil)
