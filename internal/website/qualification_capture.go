package website

import (
	"context"
	"fmt"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

// RequestContactFields creates the qualification card through the same
// visitor ledger and system-message path used by website contact capture.
func (s *WebsiteService) RequestContactFields(ctx context.Context, org, conversation string, requested []QualificationField) error {
	if len(requested) == 0 || len(requested) > 20 {
		return ErrContactRequestUnavailable
	}
	return s.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		visitor, err := (websiteRepository{}).LockQualificationVisitor(ctx, tx, org, conversation)
		if err != nil {
			return fmt.Errorf("website: load visitor for qualification request: %w", err)
		}
		scope := WebsiteSessionScope{VisitorID: visitor.VisitorID, OrganizationID: org, AccountID: visitor.AccountID, ConversationID: visitor.ConversationID}
		knownIdentity, err := (websiteRepository{}).HasVerifiedWebsiteIdentity(ctx, tx, org, conversation)
		if err != nil {
			return err
		}
		stored, err := (websiteRepository{}).StoredContactFieldKeys(ctx, tx, org, conversation)
		if err != nil {
			return err
		}
		keys := make([]string, 0, len(requested))
		byKey := make(map[string]QualificationField, len(requested))
		for _, field := range requested {
			if !qualificationFieldValid(field) {
				return ErrContactRequestUnavailable
			}
			if _, exists := byKey[field.Key]; exists {
				return ErrContactRequestUnavailable
			}
			keys = append(keys, field.Key)
			byKey[field.Key] = field
		}
		missing := s.captureRule.QualificationFields(keys, stored, knownIdentity, visitor.CaptureStatus != "not_requested")
		if len(missing) == 0 {
			return nil
		}
		fields := make([]QualificationField, 0, len(missing))
		required := make([]string, 0, len(missing))
		for _, key := range missing {
			field := byKey[key]
			fields = append(fields, field)
			if field.Required {
				required = append(required, key)
			}
		}
		return s.storeContactRequest(ctx, tx, scope, contactRequestPayload{Fields: missing, RequiredFields: required, QualificationFields: fields}, "To prepare your quote, please share these details.")
	})
}

func qualificationFieldValid(field QualificationField) bool {
	if len(field.Key) == 0 || len(field.Key) > 64 || len(field.Label) == 0 || len(field.Label) > 100 {
		return false
	}
	switch field.Type {
	case "text", "email", "phone", "number", "choice":
		return true
	}
	return false
}
