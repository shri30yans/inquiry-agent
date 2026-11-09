package conversations

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// reopenConversationForInbound applies the customer reply lifecycle after a
// newly inserted inbound message. The caller holds the conversation row lock.
func reopenConversationForInbound(ctx context.Context, tx db.Querier, orgID, conversationID string) error {
	return (lifecycleRepository{q: tx}).reopenForInbound(ctx, orgID, conversationID)
}
