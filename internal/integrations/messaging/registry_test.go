package messaging

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// stubProvider is a minimal Provider used to exercise the registry's assertions.
type stubProvider struct {
	channel  string
	provider string
}

func (s stubProvider) Channel() string            { return s.channel }
func (s stubProvider) Provider() string           { return s.provider }
func (s stubProvider) Capabilities() Capabilities { return Capabilities{Push: true} }
func (s stubProvider) TestConnection(context.Context, Account) error {
	return nil
}

func TestRegistryResolvesNothingWithoutAnAdapter(t *testing.T) {
	// This test binary links the contract but no adapter, so whatsapp_cloud is a
	// name the matrix knows and the build cannot serve. The distinction is the
	// point: "the DB allows this provider" and "this process can talk to it" are
	// different facts, and a caller must be able to tell them apart with errors.Is.
	p, err := ForProvider(ProviderWhatsAppCloud)
	if !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("ForProvider error = %v, want ErrNotImplemented", err)
	}
	if p != nil {
		t.Fatal("ForProvider returned a provider alongside ErrNotImplemented")
	}
	if !strings.Contains(err.Error(), "whatsapp_cloud") {
		t.Errorf("error should name the provider: %v", err)
	}
}

func TestRegistryRejectsUnknownProvider(t *testing.T) {
	_, err := ForProvider("telegram")
	if errors.Is(err, ErrNotImplemented) {
		t.Fatal("an unlisted provider was reported as unimplemented rather than unknown")
	}
	if !strings.Contains(err.Error(), "unknown provider") {
		t.Errorf("error = %v", err)
	}
}

func TestRegistryRejectsBadRegistration(t *testing.T) {
	var nilFactory ProviderFactory
	if err := RegisterProvider("", nilFactory); err == nil {
		t.Fatal("an empty provider name registered")
	}
	if err := RegisterProvider("test_provider", nil); err == nil {
		t.Fatal("a nil factory registered")
	}
	if err := RegisterProvider("test_provider", func(Deps) (Provider, error) {
		return stubProvider{channel: ChannelWhatsApp, provider: "test_provider"}, nil
	}); err != nil {
		t.Fatalf("first registration: %v", err)
	}
	// A second registration of the same name would mean two code paths claiming to
	// own one channel, so one of them would be silently dead.
	err := RegisterProvider("test_provider", func(Deps) (Provider, error) {
		return stubProvider{channel: ChannelWhatsApp, provider: "test_provider"}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("duplicate registration error = %v", err)
	}
}

func TestRegistryChecksFactorySelfReport(t *testing.T) {
	if err := RegisterProvider("test_wrong_name", func(Deps) (Provider, error) {
		return stubProvider{channel: ChannelWhatsApp, provider: "test_other"}, nil
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := ForProvider("test_wrong_name"); err == nil {
		t.Fatal("a factory that reports a different provider name was accepted")
	}

	if err := RegisterProvider("test_wrong_channel", func(Deps) (Provider, error) {
		return stubProvider{channel: "email", provider: "test_wrong_channel"}, nil
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := ForProvider("test_wrong_channel"); err == nil {
		t.Fatal("a messaging adapter claiming channel email was accepted")
	}

	if err := RegisterProvider("test_nil", func(Deps) (Provider, error) { return nil, nil }); err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := ForProvider("test_nil"); err == nil {
		t.Fatal("a factory returning a nil provider was accepted")
	}
}

func TestFactoryReceivesDefaultedDeps(t *testing.T) {
	var saw Deps
	if err := RegisterProvider("test_deps", func(deps Deps) (Provider, error) {
		saw = deps
		return stubProvider{channel: ChannelWhatsApp, provider: "test_deps"}, nil
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := ForProviderWithDeps("test_deps", Deps{}); err != nil {
		t.Fatalf("ForProviderWithDeps: %v", err)
	}
	// An adapter must never see a zero ceiling: it would become an unbounded HTTP
	// client or a webhook body of unlimited size.
	if saw.Limits.MaxResponseBytes <= 0 || saw.Limits.RequestTimeout <= 0 {
		t.Errorf("factory got zero limits: %+v", saw.Limits)
	}
	if saw.Clock == nil {
		t.Error("factory got a nil clock")
	}
}

func TestCapabilitiesForAndSupportsPush(t *testing.T) {
	caps, ok := CapabilitiesFor(ProviderWhatsAppCloud)
	if !ok {
		t.Fatal("whatsapp_cloud is missing from the capability matrix")
	}
	// Push true is load-bearing: WhatsApp has no inbox to poll, so a scheduler that
	// assumed otherwise would strand every inbound customer message.
	if !caps.Push {
		t.Error("whatsapp_cloud must report Push")
	}
	if !caps.Templates {
		t.Error("whatsapp_cloud must report Templates: a business-initiated conversation cannot be free text")
	}
	if !SupportsPush(ProviderWhatsAppCloud) {
		t.Error("SupportsPush disagrees with the matrix")
	}
	if SupportsPush("no_such_provider") {
		t.Error("an unknown provider reported push support")
	}
	if _, ok := CapabilitiesFor("no_such_provider"); ok {
		t.Error("CapabilitiesFor claimed an unknown provider")
	}
	if IsKnownProvider("no_such_provider") || !IsKnownProvider(ProviderWhatsAppCloud) {
		t.Error("IsKnownProvider is wrong")
	}
}

func TestProviderNamesSorted(t *testing.T) {
	names := ProviderNames()
	if len(names) != len(capabilityMatrix) {
		t.Fatalf("ProviderNames returned %v, matrix has %d", names, len(capabilityMatrix))
	}
	for i := 1; i < len(names); i++ {
		if names[i-1] > names[i] {
			t.Fatalf("ProviderNames not sorted: %v", names)
		}
	}
}
