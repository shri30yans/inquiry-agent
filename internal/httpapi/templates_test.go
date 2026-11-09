package httpapi

import (
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/templates"
)

func TestNormalizeWhatsAppTemplateInput(t *testing.T) {
	tests := []struct {
		name  string
		input templateInput
		valid bool
	}{
		{
			name:  "trims provider metadata",
			input: templateInput{AccountID: "11111111-1111-4111-8111-111111111111", Label: "  Order status  ", ProviderTemplateName: " order_update ", Language: " en_US ", BodyParameterCount: 2},
			valid: true,
		},
		{name: "rejects invalid account", input: templateInput{AccountID: "not-a-uuid", Label: "Hours", ProviderTemplateName: "hours", Language: "en_US"}},
		{name: "rejects malformed approved name", input: templateInput{AccountID: "11111111-1111-4111-8111-111111111111", Label: "Hours", ProviderTemplateName: "Hours!", Language: "en_US"}},
		{name: "rejects malformed locale", input: templateInput{AccountID: "11111111-1111-4111-8111-111111111111", Label: "Hours", ProviderTemplateName: "hours", Language: "en-us"}},
		{name: "rejects too many body variables", input: templateInput{AccountID: "11111111-1111-4111-8111-111111111111", Label: "Hours", ProviderTemplateName: "hours", Language: "en_US", BodyParameterCount: 21}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			normalized, err := templates.NormalizeWhatsAppInput(tt.input)
			got := err == nil
			if got != tt.valid {
				t.Fatalf("NormalizeWhatsAppInput() error = %v, want valid=%v", err, tt.valid)
			}
			if tt.valid && (normalized.Label != "Order status" || normalized.ProviderTemplateName != "order_update" || normalized.Language != "en_US") {
				t.Fatalf("input was not normalized: %+v", normalized)
			}
		})
	}
}
