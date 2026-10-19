package handling

import (
	"context"
	"fmt"
)

// PresenceReader keeps the handling rule independent of the presence repository.
type PresenceReader interface {
	AnyAvailable(context.Context, string) (bool, error)
}

// ContactCaptureRule exposes the contact request rule at the website channel's
// point of use.
type ContactCaptureRule struct{ presence PresenceReader }

func NewContactCaptureRule(presence PresenceReader) (ContactCaptureRule, error) {
	if presence == nil {
		return ContactCaptureRule{}, fmt.Errorf("handling: contact capture needs presence")
	}
	return ContactCaptureRule{presence: presence}, nil
}

// FieldsForHandoff asks for contact details only when nobody in the tenant can
// reply now. The website supplies the tenant scope and its handoff state.
func (r ContactCaptureRule) FieldsForHandoff(ctx context.Context, org string, handoff bool, playbookFields []string, knownIdentity, alreadyRequested bool) ([]string, error) {
	if knownIdentity || alreadyRequested {
		return nil, nil
	}
	if handoff {
		available, err := r.presence.AnyAvailable(ctx, org)
		if err != nil {
			return nil, fmt.Errorf("handling: check teammate availability: %w", err)
		}
		if available {
			return nil, nil
		}
		return []string{"email", "phone"}, nil
	}
	return append([]string(nil), playbookFields...), nil
}

// QualificationFields removes values already known and blocks all repeat
// requests after a visitor has answered, skipped, or received a request.
func (ContactCaptureRule) QualificationFields(requested, stored []string, knownIdentity, alreadyRequested bool) []string {
	if knownIdentity || alreadyRequested {
		return nil
	}
	known := make(map[string]bool, len(stored))
	for _, key := range stored {
		known[key] = true
	}
	fields := make([]string, 0, len(requested))
	for _, key := range requested {
		if !known[key] {
			fields = append(fields, key)
		}
	}
	return fields
}
