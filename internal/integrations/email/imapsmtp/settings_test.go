package imapsmtp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

func rawSettings(settings AccountSettings) json.RawMessage {
	raw, err := json.Marshal(settings)
	if err != nil {
		panic(err)
	}
	return raw
}

func accountSettings(account email.Account) AccountSettings {
	var settings AccountSettings
	if err := json.Unmarshal(account.Settings, &settings); err != nil {
		panic(err)
	}
	return settings
}

func mutateAccountSettings(account *email.Account, update func(*AccountSettings)) {
	settings := accountSettings(*account)
	update(&settings)
	account.Settings = rawSettings(settings)
}

func TestNormalizedFillsConventionalPortsButNeverOverwritesAManualOne(t *testing.T) {
	cases := []struct {
		name         string
		in           AccountSettings
		wantIMAPPort int
		wantSMTPPort int
		wantIMAPTLS  TLSMode
		wantSMTPTLS  TLSMode
		wantMailbox  string
		wantIMAPUser string
		wantSMTPUser string
	}{
		{
			name:         "both modes unset take the encrypted convention",
			in:           AccountSettings{IMAPHost: "mail.example.test", SMTPHost: "mail.example.test"},
			wantIMAPPort: DefaultIMAPPortImplicit,
			wantSMTPPort: DefaultSMTPPortStartTLS,
			wantIMAPTLS:  TLSModeImplicit,
			wantSMTPTLS:  TLSModeStartTLS,
			wantMailbox:  "INBOX",
		},
		{
			name: "explicit ports survive",
			in: AccountSettings{
				IMAPHost: "mail.example.test", IMAPPort: 1143, IMAPTLS: TLSModeStartTLS,
				SMTPHost: "mail.example.test", SMTPPort: 2525, SMTPTLS: TLSModeImplicit,
			},
			wantIMAPPort: 1143,
			wantSMTPPort: 2525,
			wantIMAPTLS:  TLSModeStartTLS,
			wantSMTPTLS:  TLSModeImplicit,
			wantMailbox:  "INBOX",
		},
		{
			name: "cleartext takes the plaintext convention port",
			in: AccountSettings{
				IMAPHost: "10.0.0.5", IMAPTLS: TLSModeNone,
				SMTPHost: "10.0.0.5", SMTPTLS: TLSModeNone,
			},
			wantIMAPPort: DefaultIMAPPortStartTLS,
			wantSMTPPort: DefaultSMTPPortStartTLS,
			wantIMAPTLS:  TLSModeNone,
			wantSMTPTLS:  TLSModeNone,
			wantMailbox:  "INBOX",
		},
		{
			name: "one username serves both protocols",
			in: AccountSettings{
				IMAPHost: "mail.example.test", SMTPHost: "mail.example.test",
				SMTPUser: "ops@example.test", Mailbox: "[Gmail]/All Mail",
			},
			wantIMAPPort: DefaultIMAPPortImplicit,
			wantSMTPPort: DefaultSMTPPortStartTLS,
			wantIMAPTLS:  TLSModeImplicit,
			wantSMTPTLS:  TLSModeStartTLS,
			wantMailbox:  "[Gmail]/All Mail",
			wantIMAPUser: "ops@example.test",
			wantSMTPUser: "ops@example.test",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := tc.in.Normalized()
			if err != nil {
				t.Fatalf("Normalized: %v", err)
			}
			if out.IMAPPort != tc.wantIMAPPort || out.SMTPPort != tc.wantSMTPPort {
				t.Errorf("ports = %d/%d, want %d/%d", out.IMAPPort, out.SMTPPort, tc.wantIMAPPort, tc.wantSMTPPort)
			}
			if out.IMAPTLS != tc.wantIMAPTLS || out.SMTPTLS != tc.wantSMTPTLS {
				t.Errorf("tls = %q/%q, want %q/%q", out.IMAPTLS, out.SMTPTLS, tc.wantIMAPTLS, tc.wantSMTPTLS)
			}
			if out.Mailbox != tc.wantMailbox {
				t.Errorf("mailbox = %q, want %q", out.Mailbox, tc.wantMailbox)
			}
			if tc.wantIMAPUser != "" && out.IMAPUser != tc.wantIMAPUser {
				t.Errorf("imap_user = %q, want %q", out.IMAPUser, tc.wantIMAPUser)
			}
			if tc.wantSMTPUser != "" && out.SMTPUser != tc.wantSMTPUser {
				t.Errorf("smtp_user = %q, want %q", out.SMTPUser, tc.wantSMTPUser)
			}
		})
	}
}

func TestNormalizedRejectsConfigThatWouldWeakenSecurity(t *testing.T) {
	cases := []struct {
		name    string
		in      AccountSettings
		wantErr string
	}{
		{
			name:    "an unknown imap tls mode",
			in:      AccountSettings{IMAPHost: "h", SMTPHost: "h", IMAPTLS: "SSLv3"},
			wantErr: "imap_tls",
		},
		{
			name:    "an unknown smtp tls mode",
			in:      AccountSettings{IMAPHost: "h", SMTPHost: "h", SMTPTLS: "maybe"},
			wantErr: "smtp_tls",
		},
		{
			name: "a port outside the TCP range",
			in: AccountSettings{
				IMAPHost: "h", IMAPPort: 70000,
				SMTPHost: "h", SMTPPort: 587,
			},
			wantErr: "valid TCP ports",
		},
		{
			name: "a negative port",
			in: AccountSettings{
				IMAPHost: "h", IMAPPort: 993,
				SMTPHost: "h", SMTPPort: -1,
			},
			wantErr: "valid TCP ports",
		},
		{
			name: "cleartext imap at gmail",
			in: AccountSettings{
				IMAPHost: "imap.gmail.com", IMAPTLS: TLSModeNone, IMAPUser: "ops@gmail.com",
				SMTPHost: "smtp.gmail.com", SMTPTLS: TLSModeStartTLS,
			},
			wantErr: "requires TLS",
		},
		{
			name: "cleartext smtp at a tenant on microsoft",
			in: AccountSettings{
				IMAPHost: "outlook.office365.com", IMAPTLS: TLSModeImplicit,
				SMTPHost: "smtp.office365.com", SMTPTLS: TLSModeNone, SMTPUser: "ops@contoso.onmicrosoft.com",
			},
			wantErr: "requires TLS",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.in.Normalized()
			if err == nil {
				t.Fatalf("Normalized accepted %v, want a rejection", tc.in)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want it to mention %q", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), "assword") || strings.Contains(err.Error(), "token") {
				t.Errorf("error text carries credential vocabulary: %q", err)
			}
		})
	}
}

func TestAddressHelpersFindTheDomainThatDecidesTheTLSRule(t *testing.T) {
	cases := []struct {
		settings AccountSettings
		wantHint string
		wantDdom string
	}{
		{settings: AccountSettings{IMAPUser: "Ops@Example.Test"}, wantHint: "Ops@Example.Test", wantDdom: "example.test"},
		{settings: AccountSettings{SMTPUser: " relay@Corp.Example "}, wantHint: " relay@Corp.Example ", wantDdom: "corp.example"},
		{settings: AccountSettings{IMAPUser: "no-domain"}, wantHint: "no-domain", wantDdom: ""},
		{settings: AccountSettings{IMAPUser: "trailing@"}, wantHint: "trailing@", wantDdom: ""},
	}
	for _, tc := range cases {
		if got := tc.settings.AddressHint(); got != tc.wantHint {
			t.Errorf("AddressHint = %q, want %q", got, tc.wantHint)
		}
		if got := tc.settings.Domain(); got != tc.wantDdom {
			t.Errorf("Domain = %q, want %q", got, tc.wantDdom)
		}
	}

	// The hint exists for heuristics and error messages only; it must never be a
	// place a password could hide, and it prefers the user that carries a domain.
	both := AccountSettings{IMAPUser: "imap@example.test", SMTPUser: "smtp@other.test"}
	if got := both.AddressHint(); got != "imap@example.test" {
		t.Errorf("AddressHint with both users carrying domains = %q, want the IMAP one", got)
	}
}

func TestDecodeSettingsIsStrictAndNormalizing(t *testing.T) {
	if _, err := DecodeSettings(nil); err == nil {
		t.Error("an empty payload decoded successfully")
	}
	if _, err := DecodeSettings([]byte(`{"imap_host":"h","smtp_host":"h","bogus":1}`)); err == nil {
		t.Error("an unknown settings key decoded, so a typo would be silently ignored")
	}

	raw := `{"imap_host":" mail.example.test ","smtp_host":"mail.example.test",` +
		`"smtp_user":"ops@example.test","mailbox":"Sent"}`
	s, err := DecodeSettings([]byte(raw))
	if err != nil {
		t.Fatalf("DecodeSettings: %v", err)
	}
	if s.IMAPHost != "mail.example.test" {
		t.Errorf("IMAPHost = %q, want the surrounding space trimmed", s.IMAPHost)
	}
	if s.Mailbox != "Sent" || s.IMAPPort != DefaultIMAPPortImplicit || s.SMTPPort != DefaultSMTPPortStartTLS {
		t.Errorf("decoded settings not normalized: %+v", s)
	}
}
