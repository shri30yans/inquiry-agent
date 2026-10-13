// Package whatsappcloud implements the messaging contract over Meta's WhatsApp
// Business Platform Cloud API: HTTPS calls to graph.facebook.com for sending and
// for media, and one webhook subscription for inbound messages and delivery
// changes.
//
// Ownership: the wire. This package speaks the Graph API and nothing else. It
// does not open credentials (the caller decrypts channel_credentials and hands a
// Credentials value in), it does not persist a message or a provider event, and
// it does not decide whether a reply is allowed. Conversation policy belongs at
// the application boundary; this adapter reports Meta's authoritative result.
//
// Layout, and why:
//
//   - client.go declares transport, the seam that performs one HTTP exchange.
//     Tests replace it with a RoundTripper that returns recorded answers, so
//     request building, response parsing and the delivery-state mapping are all
//     proven without a network, exactly as the email adapter's transport seam
//     lets it be tested without a mail server.
//   - errors.go holds the provider-code refinement table. HTTP status is the
//     primary evidence and codes only sharpen it, so a code Meta adds later
//     cannot produce a wrong answer, only a less specific one.
//   - webhook.go verifies the signature over the raw bytes before anything is
//     parsed. Decoding first and verifying afterwards would mean a body that
//     fails verification has already been interpreted.
package whatsappcloud

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
)

// ProviderName is the channel_accounts.provider value this adapter serves.
const ProviderName = messaging.ProviderWhatsAppCloud

// messagingProduct is the provider's own discriminator, required on every request
// body and checked on every webhook payload: a subscription can deliver events
// for other Meta products, and a change that is not WhatsApp is not ours.
const messagingProduct = "whatsapp"

// Adapter is the WhatsApp Cloud API implementation of the messaging contract. One
// Adapter serves every account of this provider; it holds configuration and an
// HTTP client.
type Adapter struct {
	deps messaging.Deps
	// rt is the wire seam. See transport in client.go.
	rt transport
}

// New builds the adapter with explicit dependencies. Zero limits are replaced
// with the conservative defaults from messaging.DefaultLimits.
func New(deps messaging.Deps) *Adapter {
	deps = deps.WithDefaults()
	return &Adapter{deps: deps, rt: httpTransport{client: newHTTPClient(deps.Limits)}}
}

// NewWithTransport is the test constructor: it injects the wire while keeping the
// real request building and state mapping. Production code must use New or
// messaging.ForProvider.
func NewWithTransport(deps messaging.Deps, rt transport) *Adapter {
	return &Adapter{deps: deps.WithDefaults(), rt: rt}
}

// init registers the adapter so messaging.ForProvider("whatsapp_cloud") works for
// any binary that links this package.
func init() {
	if err := messaging.RegisterProvider(ProviderName, func(deps messaging.Deps) (messaging.Provider, error) {
		return New(deps), nil
	}); err != nil {
		// A duplicate registration is a wiring bug that cannot be recovered from
		// at runtime: two packages claiming one provider name means accounts
		// silently send through the wrong transport.
		panic("whatsappcloud: provider registration failed: " + err.Error())
	}
}

// Channel implements messaging.Provider.
func (a *Adapter) Channel() string { return messaging.ChannelWhatsApp }

// Provider implements messaging.Provider.
func (a *Adapter) Provider() string { return ProviderName }

// Capabilities implements messaging.Provider.
//
// Every value here is what the Cloud API actually offers, not what a WhatsApp
// client appears to offer:
//
//   - Push is true: the webhook is the only inbound channel, so the scheduler
//     must never poll this account.
//   - DeliveryReceipts and ReadReceipts are true, but read notifications are
//     controlled by the recipient's privacy setting. The absence of a read is not
//     evidence of unread, and nothing downstream may read it that way.
//   - Templates is true and load-bearing: a business-initiated conversation must
//     start from an approved template.
//   - Media is true, with the caveat that a webhook carries a media id, never the
//     bytes; messaging.MediaFetcher turns the id into a stream.
func (a *Adapter) Capabilities() messaging.Capabilities {
	return messaging.Capabilities{
		Push:             true,
		DeliveryReceipts: true,
		ReadReceipts:     true,
		Templates:        true,
		Media:            true,
	}
}

// TestConnection implements messaging.Provider. Credentials come from the wired
// messaging.CredentialResolver.
func (a *Adapter) TestConnection(ctx context.Context, acct messaging.Account) error {
	if a.deps.Credentials == nil {
		return problem(messaging.ProblemUnsupported,
			"no credential resolver is wired into this adapter, so the access token cannot be read; "+
				"use TestConnectionWithCredentials or configure messaging.Deps.Credentials",
			errors.New("whatsappcloud: no messaging.CredentialResolver in Deps"))
	}
	creds, err := a.deps.Credentials.ResolveCredentials(ctx, acct)
	if err != nil {
		return problem(messaging.ProblemUnsupported,
			"the stored credentials for this account could not be read", err)
	}
	return a.TestConnectionWithCredentials(ctx, acct, creds)
}

// TestConnectionWithCredentials implements messaging.ConnectionTester.
//
// It reads the business phone number the account claims to be. That single call
// proves the three things that actually go wrong in this connector: the token is
// current, it carries the messaging permission for this number, and the
// phone_number_id in settings names a number this application owns. The answer is
// classified into an actionable problem and passed through redact, so it can
// never contain the token it just failed to use.
func (a *Adapter) TestConnectionWithCredentials(ctx context.Context, acct messaging.Account, creds messaging.Credentials) error {
	settings, err := settingsFor(acct)
	if err != nil {
		return problem(messaging.ProblemUnsupported, err.Error(), err)
	}
	if err := requireCredential(creds); err != nil {
		return err
	}
	endpoint := settings.endpoint() + "?fields=id,verified_name,messaging_product"
	result := a.do(ctx, http.MethodGet, endpoint, creds.AccessToken, nil)
	if result.StatusCode == http.StatusOK && result.Cause == nil {
		a.log(ctx, slog.LevelInfo, "whatsapp connection test",
			slog.String("account_id", acct.ID),
			slog.String("phone_number_id", settings.PhoneNumberID),
		)
		return nil
	}
	return connectionProblemFor(result)
}

// log emits an adapter event through the wired logger. Message content and tokens
// never reach it; the values logged are identifiers and counts.
func (a *Adapter) log(ctx context.Context, level slog.Level, msg string, attrs ...slog.Attr) {
	if a.deps.Log == nil {
		return
	}
	a.deps.Log.LogAttrs(ctx, level, msg, attrs...)
}

// recipientAddress is the "to" value: Meta wants the wa_id form (digits, no plus
// or punctuation), which is what Contact.ProviderID holds when the provider
// supplied it and what a normalized E.164 address reduces to otherwise.
func recipientAddress(to messaging.Contact) (string, error) {
	if to.ProviderID != "" {
		return to.ProviderID, nil
	}
	normalized := normalizedDigits(to.Address)
	if normalized == "" {
		return "", fmt.Errorf("whatsappcloud: recipient %q is not a usable phone number; provide a wa_id or an E.164 address", to.Address)
	}
	return normalized, nil
}

// normalizedDigits strips the leading plus from an E.164 number, returning "" for
// anything messaging.NormalizeNumberIdentity would reject.
func normalizedDigits(raw string) string {
	e164 := messaging.NormalizeNumberIdentity(raw)
	if e164 == "" {
		return ""
	}
	return e164[1:]
}

// requireCredential refuses to proceed on an account with no access token.
//
// Checking before the transport does it means the failure names the missing
// credential rather than an endpoint that was never contacted, and no call is
// billed for a request the provider could not have authorized.
func requireCredential(creds messaging.Credentials) error {
	if strings.TrimSpace(creds.AccessToken) == "" {
		return problem(messaging.ProblemCredentials,
			"this account has no WhatsApp access token stored (credential key whatsapp_access_token), "+
				"so no request was attempted", nil)
	}
	return nil
}

// Compile-time proof that this adapter satisfies every interface the platform
// asks of it. Failing here is better than failing in the worker.
var (
	_ messaging.Provider         = (*Adapter)(nil)
	_ messaging.ConnectionTester = (*Adapter)(nil)
	_ messaging.Sender           = (*Adapter)(nil)
	_ messaging.MediaFetcher     = (*Adapter)(nil)
	_ messaging.WebhookVerifier  = (*Adapter)(nil)
)
