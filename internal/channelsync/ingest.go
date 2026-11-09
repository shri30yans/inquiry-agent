package channelsync

import (
	"context"

	"github.com/zyphrlabs/inquiry-agent/internal/conversations"
	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// Ingest applies the conversations use case in the transaction owned by the
// inbound provider event.
type Ingest interface {
	Ingest(context.Context, db.Querier, conversations.IngestInput) (conversations.IngestResult, error)
}

// DeliveryStatus applies provider delivery evidence within its event transaction.
type DeliveryStatus interface {
	UpdateStatus(context.Context, db.Querier, string, messaging.StatusUpdate) (bool, error)
}
