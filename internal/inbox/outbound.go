package inbox

import (
	"context"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// StalledSendAge is how long a reply may stay queued before its outcome is
// treated as unknown. It comfortably exceeds the provider send timeouts.
const StalledSendAge = 10 * time.Minute

// ExpireStalledSends marks replies that were recorded but never finished as
// unknown and in need of reconciliation. Such a reply may or may not have
// reached the customer, so a person must confirm it; it is never resent.
func ExpireStalledSends(ctx context.Context, database *db.DB) (int64, error) {
	var expired int64
	err := database.Querier().QueryRow(ctx, `
		WITH expired AS (
			UPDATE messages
			SET delivery_status='unknown', reconcile_required=true,
			    delivery_detail='The send did not finish. Confirm with the customer whether it arrived before sending again.'
			WHERE direction='outbound' AND delivery_status='queued' AND created_at<now()-make_interval(secs=>$1)
			RETURNING org_id,client_request_id,id
		), marked_drafts AS (
			UPDATE drafts d
			SET auto_reply_state='unknown', status='cancelled',
			    rejection_reason='delivery state unknown; reconcile before retry', sent_message_id=e.id
			FROM expired e
			WHERE d.org_id=e.org_id AND d.auto_request_id=e.client_request_id AND d.auto_reply_state='sending'
			RETURNING d.id
		)
		SELECT count(*) FROM expired`, int(StalledSendAge.Seconds())).Scan(&expired)
	if err != nil {
		return 0, err
	}
	return expired, nil
}
