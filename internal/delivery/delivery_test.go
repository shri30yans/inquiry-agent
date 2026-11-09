package delivery

import (
	"testing"
	"time"
)

func TestProviderDeliveryTransition(t *testing.T) {
	checked := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	earlier := checked.Add(-time.Minute)
	later := checked.Add(time.Minute)
	tests := []struct {
		name      string
		current   string
		incoming  string
		eventAt   time.Time
		checkedAt *time.Time
		reconcile bool
		want      string
		wantApply bool
	}{
		{name: "delivered overrides stale failure evidence", current: "failed", incoming: "delivered", eventAt: earlier, checkedAt: &checked, want: "delivered", wantApply: true},
		{name: "read overrides stale failure evidence", current: "failed", incoming: "read", eventAt: earlier, checkedAt: &checked, want: "read", wantApply: true},
		{name: "failure cannot regress delivered", current: "delivered", incoming: "failed", eventAt: later, checkedAt: &checked, want: "delivered"},
		{name: "failure cannot regress read", current: "read", incoming: "failed", eventAt: later, checkedAt: &checked, want: "read"},
		{name: "delivered cannot regress read", current: "read", incoming: "delivered", eventAt: later, checkedAt: &checked, want: "read"},
		{name: "stale sent cannot clear failure", current: "failed", incoming: "accepted_by_provider", eventAt: earlier, checkedAt: &checked, want: "failed"},
		{name: "later sent can supersede failure", current: "failed", incoming: "accepted_by_provider", eventAt: later, checkedAt: &checked, want: "accepted_by_provider", wantApply: true},
		{name: "provider answer resolves local unknown", current: "unknown", incoming: "failed", eventAt: earlier, checkedAt: &checked, reconcile: true, want: "failed", wantApply: true},
		{name: "duplicate current state is harmless", current: "delivered", incoming: "delivered", eventAt: later, checkedAt: &checked, want: "delivered", wantApply: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, apply := providerDeliveryTransition(test.current, test.incoming, test.eventAt, test.checkedAt, test.reconcile)
			if got != test.want || apply != test.wantApply {
				t.Fatalf("providerDeliveryTransition() = (%q, %v), want (%q, %v)", got, apply, test.want, test.wantApply)
			}
		})
	}
}
