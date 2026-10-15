package httpapi

import (
	"encoding/json"
	"errors"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging/whatsappcloud"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
)

// Test endpoints are permitted only in development. User-controlled settings
// cannot redirect a hosted Meta bearer token to an arbitrary server.
func normalizeWhatsAppChannelSettings(raw json.RawMessage, mode config.Mode) (json.RawMessage, error) {
	settings, err := whatsappcloud.DecodeSettings(raw)
	if err != nil {
		return nil, err
	}
	if mode != config.ModeDevelopment && settings.BaseURL != "https://graph.facebook.com" {
		return nil, errors.New("WhatsApp must use the official Meta API endpoint")
	}
	return json.Marshal(settings)
}
