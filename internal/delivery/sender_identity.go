package delivery

import (
	"net/mail"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
)

type SenderIdentity struct {
	Kind, Value, Raw, Channel, DisplayName string
	ProviderVerified                       bool
}

func EmailSender(address, displayName string) (SenderIdentity, bool) {
	parsed, err := mail.ParseAddress(strings.TrimSpace(address))
	if err != nil || parsed.Address == "" {
		return SenderIdentity{}, false
	}
	return SenderIdentity{Kind: "email", Value: strings.ToLower(parsed.Address), Raw: address, Channel: "email", DisplayName: strings.TrimSpace(displayName)}, true
}

func WhatsAppSender(contact messaging.Contact) (SenderIdentity, bool) {
	raw := contact.Address
	if raw == "" {
		raw = contact.ProviderID
	}
	number := messaging.NormalizeNumberIdentity(raw)
	if number == "" {
		return SenderIdentity{}, false
	}
	return SenderIdentity{Kind: "phone", Value: number, Raw: raw, Channel: "whatsapp", DisplayName: strings.TrimSpace(contact.DisplayName), ProviderVerified: true}, true
}
