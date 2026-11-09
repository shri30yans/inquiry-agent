package httpapi

import (
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/templates"
)

func TestNormalizeEmailReplyTemplateInput(t *testing.T) {
	tests := []struct {
		name           string
		input          emailReplyTemplateInput
		valid          bool
		wantNormalized *emailReplyTemplateInput
	}{
		{
			name:           "trims label and subject but preserves reply text",
			input:          emailReplyTemplateInput{Label: "  Hours  ", Subject: "  Opening times  ", Body: "\nWe open at 9.\n"},
			valid:          true,
			wantNormalized: &emailReplyTemplateInput{Label: "Hours", Subject: "Opening times", Body: "\nWe open at 9.\n"},
		},
		{name: "requires a name", input: emailReplyTemplateInput{Subject: "Subject", Body: "Reply"}},
		{name: "requires nonblank reply text", input: emailReplyTemplateInput{Label: "Hours", Body: " \n "}},
		{name: "limits name by Unicode characters", input: emailReplyTemplateInput{Label: strings.Repeat("界", 121), Body: "Reply"}},
		{name: "limits subject", input: emailReplyTemplateInput{Label: "Hours", Subject: strings.Repeat("s", 999), Body: "Reply"}},
		{name: "limits reply text", input: emailReplyTemplateInput{Label: "Hours", Body: strings.Repeat("r", 10001)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, err := templates.NormalizeEmailReplyInput(tt.input)
			got := err == nil
			if got != tt.valid {
				t.Fatalf("NormalizeEmailReplyInput() error = %v, want valid=%v", err, tt.valid)
			}
			if tt.wantNormalized != nil && input != *tt.wantNormalized {
				t.Fatalf("normalized input = %+v, want %+v", input, *tt.wantNormalized)
			}
		})
	}
}
