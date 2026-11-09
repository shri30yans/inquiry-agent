package conversations

import (
	"context"
	"fmt"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type lifecycleRepository struct{ q db.Querier }

func (r lifecycleRepository) reopenForInbound(ctx context.Context, orgID, conversationID string) error {
	var previous string
	if err := r.q.QueryRow(ctx, `SELECT status FROM conversations WHERE id=$1::uuid AND org_id=$2::uuid FOR UPDATE`, conversationID, orgID).Scan(&previous); err != nil {
		return fmt.Errorf("read conversation before inbound reopen: %w", err)
	}
	_, err := r.q.Exec(ctx, `UPDATE conversations SET status='open',resolved_at=NULL WHERE id=$1::uuid AND org_id=$2::uuid AND status IN ('waiting_customer','pending_approval','resolved','archived')`, conversationID, orgID)
	if err == nil && previous == "resolved" {
		_, err = r.q.Exec(ctx, `INSERT INTO conversation_activity_events(org_id,conversation_id,kind) VALUES($1::uuid,$2::uuid,'reopened')`, orgID, conversationID)
	}
	if err != nil {
		return fmt.Errorf("reopen conversation for new inbound message: %w", err)
	}
	return nil
}
