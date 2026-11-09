package conversations

import (
	"context"
	"fmt"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type systemMessageRepository struct{ q db.Querier }

func (r systemMessageRepository) store(ctx context.Context, input SystemMessageInput) (string, error) {
	var messageID string
	err := r.q.QueryRow(ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,kind,body_text,headers,sent_at,received_at,created_at)
		SELECT $1::uuid,$2::uuid,$3::uuid,'system','website',$4,$5,$6::jsonb,now(),now(),now()
		WHERE EXISTS(SELECT 1 FROM conversations WHERE id=$2::uuid AND org_id=$1::uuid AND account_id=$3::uuid AND channel='website')
		RETURNING id::text`, input.OrganizationID, input.ConversationID, input.AccountID, string(input.Kind), input.Body, string(input.Payload)).Scan(&messageID)
	if err != nil {
		return "", fmt.Errorf("conversations: store system message: %w", err)
	}
	if _, err := r.q.Exec(ctx, `UPDATE conversations SET message_count=message_count+1,last_message_at=GREATEST(COALESCE(last_message_at,now()),now()),updated_at=now() WHERE id=$1::uuid AND org_id=$2::uuid AND account_id=$3::uuid`, input.ConversationID, input.OrganizationID, input.AccountID); err != nil {
		return "", fmt.Errorf("conversations: advance system message timestamp: %w", err)
	}
	return messageID, nil
}
