package handling

import (
	"context"
	"errors"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

var ErrOrganizationInactive = errors.New("handling: organization is not active")
var ErrDraftUnavailable = errors.New("handling: reply context is no longer available")

// Transactions is the transaction boundary needed by handling repositories.
type Transactions interface {
	Tx(context.Context, func(context.Context, db.Querier) error) error
}

type OutboundEvents interface {
	Record(context.Context, db.Querier, string, string, any) (string, error)
}

type ReplyDraft struct{ Status, AutoState, Channel, SourceMessageID, Body, AutoRequestID, Source string }
type ReplyContext struct {
	LatestInboundID string
	Draft           *ReplyDraft
}

// ReplyLocker is the conversation lock and latest-message fence required to
// apply a deterministic answer without racing a newer inbound message.
type ReplyLocker interface {
	LockReplyContext(context.Context, db.Querier, string, string, string) (ReplyContext, error)
}
