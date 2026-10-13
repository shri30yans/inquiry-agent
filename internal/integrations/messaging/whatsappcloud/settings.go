package whatsappcloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
)

// DefaultAPIVersion is the Graph API version used when channel_accounts.settings
// does not pin one.
//
// The version is part of the stored settings rather than a compile-time constant
// because Meta sunsets Graph versions on a published schedule: pinning it in the
// database lets an operator move one account to a newer version without a
// redeploy, and keeps a working account from silently breaking when the version
// this binary defaults to reaches its end of life.
const DefaultAPIVersion = "v26.0"

// DefaultBaseURL is Meta's Graph API host. It is overridable only for a local
// test peer; see AccountSettings.Normalized.
const DefaultBaseURL = "https://graph.facebook.com"

// AccountSettings is the decoded content of channel_accounts.settings for a
// WhatsApp Cloud account.
//
// It is an explicit struct rather than a map because a mistyped phone number id
// must fail with a clear message instead of sending through somebody else's
// business account. The database does not validate this payload
// (migrations/0003_channel_accounts.sql); this type does.
type AccountSettings struct {
	// PhoneNumberID is the WhatsApp Business Phone Number id, the path segment
	// every send is addressed to. It is a Meta-assigned numeric id, not the
	// customer-visible phone number.
	PhoneNumberID string `json:"phone_number_id"`
	// BusinessAccountID is the WhatsApp Business Account (WABA) id, recorded so
	// an inbound webhook entry can be attributed to this account.
	BusinessAccountID string `json:"waba_id"`
	// APIVersion pins the Graph version for this account. Empty uses
	// DefaultAPIVersion.
	APIVersion string `json:"api_version"`
	// BaseURL overrides the Graph host. Production leaves it empty.
	BaseURL string `json:"base_url"`
}

// Normalized fills defaults and rejects configurations that would silently send
// through the wrong endpoint: a missing phone number id, an unparseable API
// version, or a cleartext base URL that is not a loopback test server.
func (s AccountSettings) Normalized() (AccountSettings, error) {
	out := s
	out.PhoneNumberID = strings.TrimSpace(out.PhoneNumberID)
	out.BusinessAccountID = strings.TrimSpace(out.BusinessAccountID)
	out.APIVersion = strings.TrimSpace(out.APIVersion)
	out.BaseURL = strings.TrimRight(strings.TrimSpace(out.BaseURL), "/")

	if out.APIVersion == "" {
		out.APIVersion = DefaultAPIVersion
	}
	if !validAPIVersion(out.APIVersion) {
		return out, fmt.Errorf("whatsappcloud: api_version %q must look like v26.0", out.APIVersion)
	}
	if out.BaseURL == "" {
		out.BaseURL = DefaultBaseURL
	}
	u, err := url.Parse(out.BaseURL)
	if err != nil {
		return out, fmt.Errorf("whatsappcloud: base_url %q is not a URL: %w", out.BaseURL, err)
	}
	if u.Scheme != "https" && !isLoopbackHost(u.Hostname()) {
		return out, fmt.Errorf("whatsappcloud: base_url %q must use https; a cleartext Graph endpoint is only permitted for a loopback test server", out.BaseURL)
	}
	if u.Host == "" {
		return out, errors.New("whatsappcloud: base_url has no host")
	}
	if out.PhoneNumberID == "" {
		return out, errors.New("whatsappcloud: phone_number_id is required; a WhatsApp account cannot send without the business phone number id it is addressed to")
	}
	return out, nil
}

// endpoint builds the URL for one Graph path segment, e.g.
// "{base}/{version}/{phoneNumberID}/messages".
func (s AccountSettings) endpoint(segments ...string) string {
	parts := make([]string, 0, len(segments)+3)
	parts = append(parts, s.BaseURL, s.APIVersion, url.PathEscape(s.PhoneNumberID))
	for _, seg := range segments {
		if seg != "" {
			parts = append(parts, url.PathEscape(seg))
		}
	}
	return strings.Join(parts, "/")
}

// mediaEndpoint builds the URL for one media id, which lives at the API root
// rather than under a business phone number.
func (s AccountSettings) mediaEndpoint(mediaID string) string {
	return strings.Join([]string{s.BaseURL, s.APIVersion, url.PathEscape(mediaID)}, "/")
}

// validAPIVersion accepts a version shaped like "v26.0": a letter v, one or more
// digits, a dot, one or more digits. Anything else is a typo that would produce
// opaque 404s from the provider.
func validAPIVersion(v string) bool {
	if len(v) < 4 || v[0] != 'v' {
		return false
	}
	dot := strings.IndexByte(v, '.')
	if dot <= 1 || dot == len(v)-1 {
		return false
	}
	for i := 1; i < len(v); i++ {
		c := v[i]
		if i == dot {
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func isLoopbackHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// DecodeSettings decodes a channel_accounts.settings payload into explicit
// fields. An unknown key is an error rather than a silent no-op: a settings blob
// written by a newer adapter must not be read as if it were understood.
func DecodeSettings(raw json.RawMessage) (AccountSettings, error) {
	if len(raw) == 0 {
		return AccountSettings{}, errors.New("whatsappcloud: settings payload is empty")
	}
	var s AccountSettings
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return s, fmt.Errorf("whatsappcloud: decode settings: %w", err)
	}
	return s.Normalized()
}

// settingsFor normalizes the settings of one account for transport use.
func settingsFor(acct messaging.Account) (AccountSettings, error) {
	s, err := DecodeSettings(acct.Settings)
	if err != nil {
		return s, fmt.Errorf("whatsappcloud: account %s: %w", acct.ID, err)
	}
	return s, nil
}
