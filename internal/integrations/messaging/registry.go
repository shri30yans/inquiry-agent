package messaging

import (
	"errors"
	"fmt"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations"
)

// ProviderFactory builds a messaging adapter with explicit collaborators.
type ProviderFactory = integrations.Factory[Provider, Deps]

var providers = integrations.NewCatalog[Provider, Deps, Capabilities](ChannelWhatsApp)

var capabilityMatrix = map[string]Capabilities{
	ProviderWhatsAppCloud: {
		Push: true, DeliveryReceipts: true, ReadReceipts: true, Templates: true, Media: true,
	},
}

func init() {
	for name, capabilities := range capabilityMatrix {
		if err := providers.Declare(name, capabilities); err != nil {
			panic("messaging: declare provider: " + err.Error())
		}
	}
}

// RegisterProvider makes an adapter available to ForProvider. A custom
// provider can register directly; call DeclareProvider as well when it should
// appear in capability and known-provider queries.
func RegisterProvider(name string, factory ProviderFactory) error {
	return providers.Register(name, factory)
}

// DeclareProvider adds channel-specific capabilities for a custom provider.
// Applications call this before RegisterProvider when they want the provider
// included in built-in discovery and capability queries.
func DeclareProvider(name string, capabilities Capabilities) error {
	return providers.Declare(name, capabilities)
}

func ForProvider(name string) (Provider, error) { return ForProviderWithDeps(name, Deps{}) }

// ForProviderWithDeps builds an adapter with bounded defaults and validates its
// self-reported provider and channel identity.
func ForProviderWithDeps(name string, deps Deps) (Provider, error) {
	provider, err := providers.New(name, deps.WithDefaults())
	if err == nil {
		return provider, nil
	}
	if errors.Is(err, integrations.ErrNotImplemented) {
		return nil, fmt.Errorf("%w: %q is known but unwired; implemented providers: %s", ErrNotImplemented, name, strings.Join(RegisteredAdapters(), ", "))
	}
	if errors.Is(err, integrations.ErrUnknownProvider) {
		return nil, fmt.Errorf("messaging: unknown provider %q (known: %s)", name, strings.Join(ProviderNames(), ", "))
	}
	return nil, err
}

func CapabilitiesFor(name string) (Capabilities, bool) { return providers.Capabilities(name) }
func IsKnownProvider(name string) bool                 { return providers.IsKnown(name) }
func ProviderNames() []string                          { return providers.Names() }
func RegisteredAdapters() []string                     { return providers.RegisteredNames() }

func SupportsPush(name string) bool {
	caps, ok := CapabilitiesFor(name)
	return ok && caps.Push
}
