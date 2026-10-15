package inbox

import (
	"context"
	"fmt"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// reopenConversationForInbound applies the shared customer-reply lifecycle to
// a conversation after a new inbound message has been inserted. The callers
// already hold the conversation row lock from their upsert, and invoke this
// only after message deduplication succeeds.
func reopenConversationForInbound(ctx context.Context, tx db.Querier, orgID, conversationID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE conversations
		SET status='open', resolved_at=NULL
		WHERE id=$1::uuid AND org_id=$2::uuid
		  AND status IN ('waiting_customer','pending_approval','resolved','archived')`,
		conversationID, orgID)
	if err != nil {
		return fmt.Errorf("reopen conversation for new inbound message: %w", err)
	}
	return nil
}
