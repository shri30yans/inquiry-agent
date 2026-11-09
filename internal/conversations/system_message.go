package conversations

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

type SystemMessageKind string

const SystemMessageContactRequest SystemMessageKind = "contact_request"

type SystemMessageInput struct {
	OrganizationID string
	AccountID      string
	ConversationID string
	Kind           SystemMessageKind
	Body           string
	Payload        json.RawMessage
}

// StoreSystemMessage stores a typed, visitor-visible system message in the
// conversation history and advances its message timestamp atomically.
func (i *Ingest) StoreSystemMessage(ctx context.Context, tx db.Querier, input SystemMessageInput) (string, error) {
	if tx == nil || ids.Validate(input.OrganizationID) != nil || ids.Validate(input.AccountID) != nil || ids.Validate(input.ConversationID) != nil {
		return "", errors.New("conversations: system message needs a transaction and valid tenant scope")
	}
	if input.Kind != SystemMessageContactRequest || strings.TrimSpace(input.Body) == "" || utf8.RuneCountInString(input.Body) > 1000 || !json.Valid(input.Payload) {
		return "", errors.New("conversations: invalid system message")
	}
	return (systemMessageRepository{q: tx}).store(ctx, input)
}
