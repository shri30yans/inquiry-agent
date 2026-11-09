package notifications

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

func NotifyOverdueEscalations(ctx context.Context, database *db.DB) (int64, error) {
	return (repository{database: database}).notifyOverdueEscalations(ctx)
}
