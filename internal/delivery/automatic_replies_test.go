package delivery

import "testing"

func TestAutomaticEmailRecipientRejectsLoopsAndAmbiguousAddresses(t *testing.T) {
	tests := []struct {
		name    string
		replyTo string
		own     string
		want    string
		wantErr bool
	}{
		{name: "valid address", replyTo: "Customer <customer@example.com>", own: "support@example.com", want: "customer@example.com"},
		{name: "self address", replyTo: "support@example.com", own: "support@example.com", wantErr: true},
		{name: "multiple recipients", replyTo: "a@example.com, b@example.com", own: "support@example.com", wantErr: true},
		{name: "no reply", replyTo: "noreply@example.com", own: "support@example.com", wantErr: true},
		{name: "missing recipient", replyTo: "", own: "support@example.com", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := automaticEmailRecipient(test.replyTo, test.own)
			if (err != nil) != test.wantErr || got != test.want {
				t.Fatalf("automaticEmailRecipient(%q, %q) = (%q, %v), want (%q, error=%v)", test.replyTo, test.own, got, err, test.want, test.wantErr)
			}
		})
	}
}
