package httpapi

import (
	"encoding/json"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"testing"
)

func TestHostedWhatsAppSettingsCannotRedirectCredentials(t *testing.T) {
	for _, raw := range []string{
		"{\"phone_number_id\":\"123456\",\"base_url\":\"https://attacker.example\"}",
		"{\"phone_number_id\":\"123456\",\"base_url\":\"http://127.0.0.1:8080\"}",
		"{\"phone_number_id\":\"123456\",\"password\":\"secret\"}",
	} {
		if _, err := normalizeWhatsAppChannelSettings(json.RawMessage(raw), config.ModeProduction); err == nil {
			t.Fatalf("accepted unsafe settings: %s", raw)
		}
	}
	if _, err := normalizeWhatsAppChannelSettings(json.RawMessage("{\"phone_number_id\":\"123456\"}"), config.ModeProduction); err != nil {
		t.Fatal(err)
	}
}
