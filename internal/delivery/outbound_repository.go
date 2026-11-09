package delivery

import (
	"context"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type outboundRepository struct{}

func (outboundRepository) expireStalledSends(ctx context.Context, q db.Querier, ageSeconds int) (int64, error) {
	var expired int64
	err := q.QueryRow(ctx, `WITH expired AS (UPDATE messages SET delivery_status='unknown',reconcile_required=true,delivery_detail='The send did not finish. Confirm with the customer whether it arrived before sending again.' WHERE direction='outbound' AND delivery_status='queued' AND created_at<now()-make_interval(secs=>$1) RETURNING org_id,client_request_id,id), marked_drafts AS (UPDATE drafts d SET auto_reply_state='unknown',status='cancelled',rejection_reason='delivery state unknown; reconcile before retry',sent_message_id=e.id FROM expired e WHERE d.org_id=e.org_id AND d.auto_request_id=e.client_request_id AND d.auto_reply_state='sending' RETURNING d.id) SELECT count(*) FROM expired`, ageSeconds).Scan(&expired)
	return expired, err
}
