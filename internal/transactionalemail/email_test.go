package transactionalemail

import (
	"context"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

func TestRenderPasswordResetEscapesHTML(t *testing.T) {
	message, err := Render("outbox-id", "person@example.com", TemplatePasswordReset, Data{"url": "https://inquiry.example/reset?a=1&b=<unsafe>"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if message.Subject != "Reset your Inquiry password" || message.To != "person@example.com" {
		t.Fatalf("message header = %+v", message)
	}
	if !strings.Contains(message.Text, "a=1&b=<unsafe>") {
		t.Fatalf("text body did not preserve URL: %q", message.Text)
	}
	if !strings.Contains(message.HTML, "&amp;") || !strings.Contains(message.HTML, "%3cunsafe%3e") {
		t.Fatalf("HTML body did not escape URL: %q", message.HTML)
	}
}

func TestRenderRejectsUnknownOrIncompleteTemplate(t *testing.T) {
	for _, tc := range []struct {
		name string
		data Data
	}{{"unknown", Data{"url": "https://example.com"}}, {TemplateWorkspaceInvite, Data{"url": "https://example.com"}}} {
		if _, err := Render("id", "person@example.com", tc.name, tc.data); err == nil {
			t.Errorf("Render(%q) succeeded", tc.name)
		}
	}
}

func TestRenderWebsiteEmailTemplatesEscapeVisitorContent(t *testing.T) {
	message, err := Render("mail-id", "person@example.com", TemplateWebsiteReply, Data{"reply": "<reply & details>"})
	if err != nil {
		t.Fatalf("Render website reply: %v", err)
	}
	if !strings.Contains(message.Text, "<reply & details>") || !strings.Contains(message.HTML, "&lt;reply &amp; details&gt;") {
		t.Fatalf("website reply content was not safely rendered: text=%q html=%q", message.Text, message.HTML)
	}
}

func TestSMTPConfigurationRequiresTLSMode(t *testing.T) {
	if _, err := NewSMTPSender(SMTPConfig{Host: "smtp.example.com", Port: "587", From: "notify@example.com", Timeout: time.Second}); err == nil {
		t.Fatal("SMTP without an explicit TLS mode succeeded")
	}
	for _, mode := range []string{"implicit", "starttls"} {
		if _, err := NewSMTPSender(SMTPConfig{Host: "smtp.example.com", Port: "587", From: "notify@example.com", TLSMode: mode, Timeout: time.Second}); err != nil {
			t.Errorf("NewSMTPSender(%s): %v", mode, err)
		}
	}
}

func TestSMTPMessageUsesQuotedPrintableForUTF8(t *testing.T) {
	from, _ := mail.ParseAddress("notify@example.com")
	to, _ := mail.ParseAddress("person@example.com")
	message := string(smtpMessage(from, to, Rendered{ID: "outbox-id", Subject: "Subject", Text: "café", HTML: "<p>café</p>"}))
	if !strings.Contains(message, "Content-Transfer-Encoding: quoted-printable") || !strings.Contains(message, "caf=C3=A9") {
		t.Fatalf("SMTP message is not safely encoded: %q", message)
	}
}

type fakeSES struct{ inputTo, inputFrom, inputSubject string }

func (f *fakeSES) SendEmail(_ context.Context, in *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	f.inputTo = in.Destination.ToAddresses[0]
	f.inputFrom = *in.FromEmailAddress
	f.inputSubject = *in.Content.Simple.Subject.Data
	return &sesv2.SendEmailOutput{MessageId: strptr("ses-message-1")}, nil
}

func TestSESSenderMapsRenderedMessage(t *testing.T) {
	fake := &fakeSES{}
	sender := &SESSender{client: fake, from: "notify@example.com"}
	id, err := sender.Send(context.Background(), Rendered{ID: "mail-id", To: "user@example.com", Subject: "Subject", Text: "Text", HTML: "<p>HTML</p>"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if id != "ses-message-1" || fake.inputTo != "user@example.com" || fake.inputFrom != "notify@example.com" || fake.inputSubject != "Subject" {
		t.Fatalf("send result id=%q fake=%+v", id, fake)
	}
}
