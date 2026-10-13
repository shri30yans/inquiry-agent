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
	tag, err := database.Querier().Exec(ctx, `
		UPDATE messages
		SET delivery_status = 'unknown',
		    reconcile_required = true,
		    delivery_detail = 'The send did not finish. Confirm with the customer whether it arrived before sending again.'
		WHERE direction = 'outbound' AND delivery_status = 'queued' AND created_at < now() - make_interval(secs => $1)`,
		int(StalledSendAge.Seconds()))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
