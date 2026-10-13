package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations"
)

// ErrNotImplemented distinguishes a known provider with no adapter from an
// unknown provider name.
var ErrNotImplemented = errors.New("email: provider has no adapter in this build")

// ProviderFactory builds an email adapter with explicit collaborators.
type ProviderFactory = integrations.Factory[Provider, Deps]

var providers = integrations.NewCatalog[Provider, Deps, Capabilities](ChannelEmail)

// RegisterProvider makes an adapter available to ForProvider. Adapters call it
// from init; duplicate registration indicates a wiring bug.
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

// ForProviderWithDeps builds an adapter with the provided dependencies and
// rejects factories that report the wrong provider or channel.
func ForProviderWithDeps(name string, deps Deps) (Provider, error) {
	provider, err := providers.New(name, deps.WithDefaults())
	if err == nil {
		return provider, nil
	}
	if errors.Is(err, integrations.ErrNotImplemented) {
		return nil, fmt.Errorf("%w: %q is known but unwired; implemented providers: %s", ErrNotImplemented, name, strings.Join(RegisteredAdapters(), ", "))
	}
	if errors.Is(err, integrations.ErrUnknownProvider) {
		return nil, fmt.Errorf("email: unknown provider %q (known: %s)", name, strings.Join(ProviderNames(), ", "))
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

// NormalizeSettings validates an adapter's provider-owned settings without
// making the application layer depend on that provider's schema.
func NormalizeSettings(name string, raw json.RawMessage) (json.RawMessage, error) {
	provider, err := ForProvider(name)
	if err != nil {
		return nil, err
	}
	normalizer, ok := provider.(SettingsNormalizer)
	if !ok {
		if len(raw) == 0 {
			return json.RawMessage(`{}`), nil
		}
		if !json.Valid(raw) {
			return nil, errors.New("email: provider settings must be valid JSON")
		}
		return append(json.RawMessage(nil), raw...), nil
	}
	return normalizer.NormalizeSettings(raw)
}

func UpdateSetup(name string, existing json.RawMessage, setup Setup, direction string) (json.RawMessage, error) {
	provider, err := ForProvider(name)
	if err != nil {
		return nil, err
	}
	adapter, ok := provider.(SetupAdapter)
	if !ok {
		return nil, errors.New("email: provider does not support inbox and outbox setup")
	}
	return adapter.UpdateSetup(existing, setup, direction)
}

func SetupForUI(name string, raw json.RawMessage) (Setup, error) {
	provider, err := ForProvider(name)
	if err != nil {
		return Setup{}, err
	}
	adapter, ok := provider.(SetupAdapter)
	if !ok {
		return Setup{}, errors.New("email: provider does not support inbox and outbox setup")
	}
	return adapter.SetupForUI(raw)
}

func SetupCredentials(name string, secrets SetupSecrets, direction string) (Credentials, error) {
	provider, err := ForProvider(name)
	if err != nil {
		return Credentials{}, err
	}
	adapter, ok := provider.(SetupAdapter)
	if !ok {
		return Credentials{}, errors.New("email: provider does not support inbox and outbox setup")
	}
	return adapter.SetupCredentials(secrets, direction)
}

func ValidateCredentialKeys(name string, keys []string) error {
	provider, err := ForProvider(name)
	if err != nil {
		return err
	}
	validator, ok := provider.(CredentialValidator)
	if !ok {
		if len(keys) != 0 {
			return errors.New("email: provider does not accept stored credentials")
		}
		return nil
	}
	return validator.ValidateCredentialKeys(keys)
}

type staticProvider struct {
	provider string
	caps     Capabilities
}

// NewCapabilitiesOnlyProvider reports a known provider's metadata without
// claiming that the provider can connect, sync, or send.
func NewCapabilitiesOnlyProvider(name string) (Provider, error) {
	caps, ok := CapabilitiesFor(name)
	if !ok {
		return nil, fmt.Errorf("email: unknown provider %q", name)
	}
	return staticProvider{provider: name, caps: caps}, nil
}

func (p staticProvider) Channel() string            { return ChannelEmail }
func (p staticProvider) Provider() string           { return p.provider }
func (p staticProvider) Capabilities() Capabilities { return p.caps }
func (p staticProvider) TestConnection(context.Context, Account) error {
	return &ConnectionError{
		Problem: ProblemNotImplemented,
		Detail:  fmt.Sprintf("provider %q is capabilities-only in this build; no connection was attempted", p.provider),
		Err:     ErrNotImplemented,
	}
}

var _ Provider = staticProvider{}
