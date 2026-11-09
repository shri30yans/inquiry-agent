package conversations

import (
	"context"
	"errors"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type PostgresInboxRepository struct {
	q  db.Querier
	tx InboxTransactions
}

type InboxTransactions interface {
	Tx(context.Context, func(context.Context, db.Querier) error) error
}

func NewPostgresInboxRepository(q db.Querier, tx InboxTransactions) (*PostgresInboxRepository, error) {
	if q == nil || tx == nil {
		return nil, errors.New("conversations: inbox querier and transaction runner are required")
	}
	return &PostgresInboxRepository{q: q, tx: tx}, nil
}
