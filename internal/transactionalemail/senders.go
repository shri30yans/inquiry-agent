package transactionalemail

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

type sesAPI interface {
	SendEmail(context.Context, *sesv2.SendEmailInput, ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error)
}

type SESSender struct {
	client sesAPI
	from   string
}

func NewSESSender(ctx context.Context, region, from string) (*SESSender, error) {
	if strings.TrimSpace(region) == "" || !validAddress(from) {
		return nil, fmt.Errorf("transactional email: SES region and valid sender address are required: %w", ErrInvalidEmail)
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("transactional email: load AWS credentials: %w", err)
	}
	return &SESSender{client: sesv2.NewFromConfig(cfg), from: from}, nil
}

func (s *SESSender) Send(ctx context.Context, m Rendered) (string, error) {
	if !validAddress(m.To) {
		return "", ErrInvalidEmail
	}
	out, err := s.client.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: &s.from,
		Destination:      &types.Destination{ToAddresses: []string{m.To}},
		Content: &types.EmailContent{Simple: &types.Message{
			Subject: &types.Content{Data: &m.Subject, Charset: strptr("UTF-8")},
			Body:    &types.Body{Text: &types.Content{Data: &m.Text, Charset: strptr("UTF-8")}, Html: &types.Content{Data: &m.HTML, Charset: strptr("UTF-8")}},
		}},
	})
	if err != nil {
		return "", fmt.Errorf("SES send email: %w", err)
	}
	if out == nil || out.MessageId == nil {
		return "", fmt.Errorf("SES send email: provider returned no message id")
	}
	return *out.MessageId, nil
}

func strptr(s string) *string { return &s }

type ConsoleSender struct {
	writer io.Writer
	logger *slog.Logger
}

func NewConsoleSender(w io.Writer, log *slog.Logger) *ConsoleSender {
	return &ConsoleSender{writer: w, logger: log}
}
func (s *ConsoleSender) Send(_ context.Context, m Rendered) (string, error) {
	if s.writer != nil {
		if _, err := fmt.Fprintf(s.writer, "To: %s\nSubject: %s\n\n%s\n", m.To, m.Subject, m.Text); err != nil {
			return "", err
		}
	}
	if s.logger != nil {
		s.logger.Info("transactional email written to development sink", "outbox_id", m.ID, "recipient", m.To, "subject", m.Subject)
	}
	return "console:" + m.ID, nil
}

type SMTPConfig struct {
	Host, Port, Username, Password, From, TLSMode string
	Timeout                                       time.Duration
}
type SMTPSender struct{ cfg SMTPConfig }

func NewSMTPSender(cfg SMTPConfig) (*SMTPSender, error) {
	if strings.TrimSpace(cfg.Host) == "" || strings.TrimSpace(cfg.Port) == "" || !validAddress(cfg.From) || (cfg.TLSMode != "implicit" && cfg.TLSMode != "starttls") || cfg.Timeout <= 0 {
		return nil, fmt.Errorf("transactional email: invalid SMTP configuration: %w", ErrInvalidEmail)
	}
	return &SMTPSender{cfg: cfg}, nil
}

func (s *SMTPSender) Send(ctx context.Context, m Rendered) (string, error) {
	if !validAddress(m.To) {
		return "", ErrInvalidEmail
	}
	address := net.JoinHostPort(s.cfg.Host, s.cfg.Port)
	dialer := net.Dialer{Timeout: s.cfg.Timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return "", fmt.Errorf("SMTP connect: %w", err)
	}
	defer conn.Close()
	if s.cfg.TLSMode == "implicit" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return "", fmt.Errorf("SMTP TLS handshake: %w", err)
		}
		conn = tlsConn
	}
	deadline := time.Now().Add(s.cfg.Timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stopCancel()
	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return "", fmt.Errorf("SMTP greeting: %w", err)
	}
	defer client.Close()
	if s.cfg.TLSMode == "starttls" {
		ok, _ := client.Extension("STARTTLS")
		if !ok {
			return "", fmt.Errorf("SMTP server does not offer required STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return "", fmt.Errorf("SMTP STARTTLS: %w", err)
		}
	}
	if s.cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
			return "", fmt.Errorf("SMTP authenticate: %w", err)
		}
	}
	from, err := mail.ParseAddress(s.cfg.From)
	if err != nil {
		return "", ErrInvalidEmail
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return "", ErrInvalidEmail
	}
	if err := client.Mail(from.Address); err != nil {
		return "", fmt.Errorf("SMTP MAIL FROM: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return "", fmt.Errorf("SMTP RCPT TO: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return "", fmt.Errorf("SMTP DATA: %w", err)
	}
	_, writeErr := io.Copy(w, bytes.NewReader(smtpMessage(from, to, m)))
	closeErr := w.Close()
	if writeErr != nil {
		return "", fmt.Errorf("SMTP write message: %w", writeErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("SMTP finish message: %w", closeErr)
	}
	return "smtp:" + m.ID, nil
}

func smtpMessage(from, to *mail.Address, m Rendered) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=\"inquiry-%s\"\r\n\r\n", from.String(), to.String(), mime.QEncoding.Encode("UTF-8", m.Subject), m.ID)
	fmt.Fprintf(&b, "--inquiry-%s\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", m.ID)
	writeQuotedPrintable(&b, m.Text)
	fmt.Fprintf(&b, "\r\n--inquiry-%s\r\nContent-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", m.ID)
	writeQuotedPrintable(&b, m.HTML)
	fmt.Fprintf(&b, "\r\n--inquiry-%s--\r\n", m.ID)
	return b.Bytes()
}

func writeQuotedPrintable(dst *bytes.Buffer, body string) {
	writer := quotedprintable.NewWriter(dst)
	_, _ = io.WriteString(writer, body)
	_ = writer.Close()
}

func validAddress(v string) bool {
	a, err := mail.ParseAddress(strings.TrimSpace(v))
	return err == nil && a.Address == strings.TrimSpace(v)
}
