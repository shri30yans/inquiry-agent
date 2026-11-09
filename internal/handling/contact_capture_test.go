package handling

import (
	"context"
	"errors"
	"testing"
)

type presenceStub struct {
	available bool
	err       error
	org       string
}

func (p *presenceStub) AnyAvailable(_ context.Context, org string) (bool, error) {
	p.org = org
	return p.available, p.err
}

func TestContactCaptureUsesTeamPresence(t *testing.T) {
	reader := &presenceStub{available: true}
	rule, err := NewContactCaptureRule(reader)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := rule.FieldsForHandoff(context.Background(), "org-1", true, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 0 || reader.org != "org-1" {
		t.Fatalf("fields=%v org=%q", fields, reader.org)
	}

	reader.available = false
	fields, err = rule.FieldsForHandoff(context.Background(), "org-1", true, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 2 || fields[0] != "email" || fields[1] != "phone" {
		t.Fatalf("fields=%v", fields)
	}
}

func TestContactCaptureDoesNotAskBeforePresenceWhenNotNeeded(t *testing.T) {
	reader := &presenceStub{}
	rule, err := NewContactCaptureRule(reader)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := rule.FieldsForHandoff(context.Background(), "org-1", false, []string{"email"}, false, false)
	if err != nil || len(fields) != 1 || fields[0] != "email" || reader.org != "" {
		t.Fatalf("fields=%v org=%q err=%v", fields, reader.org, err)
	}
	fields, err = rule.FieldsForHandoff(context.Background(), "org-1", true, nil, true, false)
	if err != nil || len(fields) != 0 || reader.org != "" {
		t.Fatalf("fields=%v org=%q err=%v", fields, reader.org, err)
	}
}

func TestContactCaptureReturnsPresenceError(t *testing.T) {
	want := errors.New("database unavailable")
	rule, err := NewContactCaptureRule(&presenceStub{err: want})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = rule.FieldsForHandoff(context.Background(), "org-1", true, nil, false, false); !errors.Is(err, want) {
		t.Fatalf("error=%v", err)
	}
}
