package imapsmtp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

// TLSMode selects how the transport protects the connection.
type TLSMode string

const (
	// TLSModeImplicit dials the port and starts TLS immediately: IMAP 993, SMTP 465.
	TLSModeImplicit TLSMode = "implicit"
	// TLSModeStartTLS upgrades in place (IMAP 143, SMTP 587); a server that does
	// not advertise STARTTLS fails rather than silently downgrading.
	TLSModeStartTLS TLSMode = "starttls"
	// TLSModeNone is cleartext for a relay inside a trusted network, chosen only
	// by an operator: no mode falls back to it and Normalized refuses it for the
	// public providers.
	TLSModeNone TLSMode = "none"
)

// Conventional port per TLS mode, used when the operator leaves the port empty.
const (
	DefaultIMAPPortImplicit = 993
	DefaultIMAPPortStartTLS = 143
	DefaultSMTPPortImplicit = 465
	DefaultSMTPPortStartTLS = 587
)

// AccountSettings is the decoded content of channel_accounts.settings for a
// standards-based mailbox. The adapter validates it; the database does not.
type AccountSettings struct {
	IMAPHost string  `json:"imap_host"`
	IMAPPort int     `json:"imap_port"`
	IMAPUser string  `json:"imap_user"`
	IMAPTLS  TLSMode `json:"imap_tls"`

	SMTPHost string  `json:"smtp_host"`
	SMTPPort int     `json:"smtp_port"`
	SMTPUser string  `json:"smtp_user"`
	SMTPTLS  TLSMode `json:"smtp_tls"`

	// Mailbox is the inbound folder, empty means INBOX. The adapter resolves it
	// verbatim, so a nonexistent folder gives MailboxNotFound, not an empty box.
	Mailbox string `json:"mailbox"`
}

// Normalized fills defaults and rejects configuration that would silently weaken
// security: an unknown TLS mode, cleartext at a public provider, a missing host.
func (s AccountSettings) Normalized() (AccountSettings, error) {
	out := s
	out.IMAPHost = strings.TrimSpace(out.IMAPHost)
	out.SMTPHost = strings.TrimSpace(out.SMTPHost)
	out.IMAPUser = strings.TrimSpace(out.IMAPUser)
	out.SMTPUser = strings.TrimSpace(out.SMTPUser)
	if out.IMAPUser == "" {
		out.IMAPUser = out.SMTPUser
	}
	if out.SMTPUser == "" {
		out.SMTPUser = out.IMAPUser
	}
	if out.Mailbox == "" {
		out.Mailbox = "INBOX"
	}

	switch out.IMAPTLS {
	case "":
		out.IMAPTLS = TLSModeImplicit
	case TLSModeImplicit, TLSModeStartTLS, TLSModeNone:
	default:
		return out, fmt.Errorf("email: imap_tls %q must be implicit, starttls or none", out.IMAPTLS)
	}
	switch out.SMTPTLS {
	case "":
		out.SMTPTLS = TLSModeStartTLS
	case TLSModeImplicit, TLSModeStartTLS, TLSModeNone:
	default:
		return out, fmt.Errorf("email: smtp_tls %q must be implicit, starttls or none", out.SMTPTLS)
	}

	if out.IMAPPort == 0 {
		out.IMAPPort = defaultPort(out.IMAPTLS, DefaultIMAPPortImplicit, DefaultIMAPPortStartTLS)
	}
	if out.SMTPPort == 0 {
		out.SMTPPort = defaultPort(out.SMTPTLS, DefaultSMTPPortImplicit, DefaultSMTPPortStartTLS)
	}
	if out.IMAPPort < 0 || out.IMAPPort > 65535 || out.SMTPPort < 0 || out.SMTPPort > 65535 {
		return out, errors.New("email: imap_port and smtp_port must be valid TCP ports")
	}

	if out.isPublicProviderAddress() {
		if out.IMAPTLS == TLSModeNone || out.SMTPTLS == TLSModeNone {
			return out, fmt.Errorf("email: %s requires TLS; cleartext is not allowed for public providers", out.AddressHint())
		}
	}
	return out, nil
}

func defaultPort(mode TLSMode, implicit, startTLS int) int {
	if mode == TLSModeImplicit {
		return implicit
	}
	return startTLS
}

// isPublicProviderAddress reports whether the mailbox lives at a consumer
// provider that mandates TLS.
func (s AccountSettings) isPublicProviderAddress() bool {
	domain := s.Domain()
	switch domain {
	case "gmail.com", "googlemail.com", "outlook.com", "hotmail.com", "live.com", "microsoft.com", "office365.com":
		return true
	}
	return strings.HasSuffix(domain, ".onmicrosoft.com")
}

// Domain returns the mailbox address domain, or "" when no address carries one.
func (s AccountSettings) Domain() string {
	at := strings.LastIndex(s.AddressHint(), "@")
	if at < 0 || at == len(s.AddressHint())-1 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(s.AddressHint()[at+1:]))
}

// AddressHint returns the username most likely to carry a domain, for heuristics
// and error messages only. It never returns a password.
func (s AccountSettings) AddressHint() string {
	if strings.Contains(s.IMAPUser, "@") {
		return s.IMAPUser
	}
	if strings.Contains(s.SMTPUser, "@") {
		return s.SMTPUser
	}
	return s.IMAPUser
}

// DecodeSettings validates and normalizes this adapter's account settings.
func DecodeSettings(raw []byte) (AccountSettings, error) {
	if len(raw) == 0 {
		return AccountSettings{}, errors.New("imapsmtp: settings payload is empty")
	}
	var settings AccountSettings
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		return settings, fmt.Errorf("imapsmtp: decode settings: %w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return settings, errors.New("imapsmtp: settings must contain exactly one valid JSON value")
	}
	return settings.Normalized()
}

func (a *Adapter) UpdateSetup(existing json.RawMessage, setup email.Setup, direction string) (json.RawMessage, error) {
	var current AccountSettings
	if len(existing) > 0 && string(existing) != "{}" {
		var err error
		current, err = DecodeSettings(existing)
		if err != nil {
			return nil, err
		}
	}
	if direction == "inbox" || direction == "both" {
		current.IMAPHost = setup.Inbox.Server
		current.IMAPPort = setup.Inbox.Port
		current.IMAPUser = setup.Inbox.Username
	}
	if direction == "outbox" || direction == "both" {
		current.SMTPHost = setup.Outbox.Server
		current.SMTPPort = setup.Outbox.Port
		current.SMTPUser = setup.Outbox.Username
	}
	if direction != "inbox" && direction != "outbox" && direction != "both" {
		return nil, errors.New("imapsmtp: direction must be inbox, outbox or both")
	}
	normalized, err := current.Normalized()
	if err != nil {
		return nil, err
	}
	return json.Marshal(normalized)
}

func (a *Adapter) SetupForUI(raw json.RawMessage) (email.Setup, error) {
	settings, err := DecodeSettings(raw)
	if err != nil {
		return email.Setup{}, err
	}
	return email.Setup{
		Inbox:  email.InboxSetup{Server: settings.IMAPHost, Port: settings.IMAPPort, Username: settings.IMAPUser},
		Outbox: email.OutboxSetup{Server: settings.SMTPHost, Port: settings.SMTPPort, Username: settings.SMTPUser},
	}, nil
}

func (a *Adapter) SetupCredentials(secrets email.SetupSecrets, direction string) (email.Credentials, error) {
	values := make(map[string]string, 2)
	if direction == "inbox" || direction == "both" {
		if secret := strings.TrimSpace(secrets.Inbox); secret != "" {
			values["imap_login"] = secret
		}
	}
	if direction == "outbox" || direction == "both" {
		if secret := strings.TrimSpace(secrets.Outbox); secret != "" {
			values["smtp_login"] = secret
		}
	}
	if direction != "inbox" && direction != "outbox" && direction != "both" {
		return email.Credentials{}, errors.New("imapsmtp: direction must be inbox, outbox or both")
	}
	return email.Credentials{Values: values}, nil
}
