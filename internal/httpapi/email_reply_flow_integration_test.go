//go:build integration

package httpapi

import (
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
	_ "github.com/zyphrlabs/inquiry-agent/internal/integrations/email/imapsmtp"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

type capturedEmail struct {
	from string
	to   []string
	body string
}
type emailCapture struct {
	mu       sync.Mutex
	messages []capturedEmail
}

func (b *emailCapture) NewSession(*smtp.Conn) (smtp.Session, error) {
	return &emailCaptureSession{backend: b}, nil
}

type emailCaptureSession struct {
	backend       *emailCapture
	authenticated bool
	current       capturedEmail
}

func (s *emailCaptureSession) AuthMechanisms() []string { return []string{sasl.Plain} }
func (s *emailCaptureSession) Auth(mechanism string) (sasl.Server, error) {
	if mechanism != sasl.Plain {
		return nil, smtp.ErrAuthUnsupported
	}
	return sasl.NewPlainServer(func(_, user, password string) error {
		if user != "support@example.test" || password != "fake-smtp-password" {
			return smtp.ErrAuthFailed
		}
		s.authenticated = true
		return nil
	}), nil
}
func (s *emailCaptureSession) Reset()        { s.current = capturedEmail{} }
func (s *emailCaptureSession) Logout() error { return nil }
func (s *emailCaptureSession) Mail(from string, _ *smtp.MailOptions) error {
	if !s.authenticated {
		return smtp.ErrAuthRequired
	}
	s.current.from = from
	return nil
}
func (s *emailCaptureSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	if !s.authenticated {
		return smtp.ErrAuthRequired
	}
	s.current.to = append(s.current.to, to)
	return nil
}
func (s *emailCaptureSession) Data(r io.Reader) error {
	body, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.current.body = string(body)
	s.backend.mu.Lock()
	s.backend.messages = append(s.backend.messages, s.current)
	s.backend.mu.Unlock()
	return nil
}
func (b *emailCapture) all() []capturedEmail {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]capturedEmail(nil), b.messages...)
}

func TestIntegrationSavedEmailReplyAnswersAnInboundMessage(t *testing.T) {
	f := dbtest.New(t)
	key := make([]byte, 32)
	box, err := secrets.NewRegistry(key)
	if err != nil {
		t.Fatal(err)
	}
	password, err := box.Seal("fake-smtp-password")
	if err != nil {
		t.Fatal(err)
	}
	capture := &emailCapture{}
	smtpServer := smtp.NewServer(capture)
	smtpServer.Domain = "localhost"
	smtpServer.AllowInsecureAuth = true
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = smtpServer.Close(); _ = listener.Close() })
	go func() { _ = smtpServer.Serve(listener) }()

	cfg := config.Config{Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test", Files: config.Files{Root: t.TempDir()}, EncryptionKey: base64.StdEncoding.EncodeToString(key)}
	server := newIntegrationServer(t, f.DB, cfg)
	api := httptest.NewServer(server.Handler())
	t.Cleanup(api.Close)
	client := newClient(t, api.URL)
	signedIn := createWorkspace(t, client, uniqueEmail(t, "agent"), "Agent", unique(t, "Email reply"))
	orgID := signedIn.Workspaces[0].ID
	var replyTemplate idResponse
	if status := client.do(http.MethodPost, "/api/email-reply-templates?org="+orgID, map[string]string{"label": "Opening hours", "subject": "Our opening hours", "body_text": "We are open from 9 am to 5 pm."}, &replyTemplate); status != http.StatusCreated {
		t.Fatalf("save reply template status=%d", status)
	}
	var saved []emailReplyTemplate
	if status := client.do(http.MethodGet, "/api/email-reply-templates?org="+orgID, nil, &saved); status != http.StatusOK || len(saved) != 1 || saved[0].ID != replyTemplate.ID {
		t.Fatalf("saved replies=%+v status=%d", saved, status)
	}

	ctx := context.Background()
	accountID, conversationID := ids.New(), ids.New()
	settings := `{"smtp_host":"127.0.0.1","smtp_port":` + strings.Split(listener.Addr().String(), ":")[1] + `,"smtp_user":"support@example.test","smtp_tls":"none"}`
	f.Exec(t, ctx, `INSERT INTO channel_accounts(id,org_id,channel,provider,status,from_address,settings,inbox_status,outbox_status) VALUES($1::uuid,$2::uuid,'email','imap_smtp','active','support@example.test',$3::jsonb,'connected','connected')`, accountID, orgID, settings)
	f.Exec(t, ctx, `INSERT INTO channel_credentials(account_id,credential_key,secret_ciphertext) VALUES($1::uuid,'smtp_login',$2)`, accountID, password)
	f.Exec(t, ctx, `INSERT INTO conversations(id,org_id,account_id,channel,subject,message_count,unread_count,last_message_at,first_inbound_at) VALUES($1::uuid,$2::uuid,$3::uuid,'email','Question about opening hours',1,1,now(),now())`, conversationID, orgID, accountID)
	f.Exec(t, ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,provider_message_id,internet_message_id,from_addr,from_name,to_addrs,subject,body_text,sent_at) VALUES($1::uuid,$2::uuid,$3::uuid,'inbound','email','imap:INBOX:9:1','<customer-1@example.test>','customer@example.test','Customer',ARRAY['support@example.test']::citext[],'Question about opening hours','Are you open today?',now())`, orgID, conversationID, accountID)

	requestID := ids.New()
	body := map[string]any{"client_request_id": requestID, "subject": saved[0].Subject, "body": "We are open weekdays from 9 am to 5 pm."}
	var outcome deliveryResponse
	path := "/api/conversations/" + conversationID + "/reply?org=" + orgID
	if status := client.do(http.MethodPost, path, body, &outcome); status != http.StatusOK || outcome.State != "accepted_by_provider" {
		t.Fatalf("reply outcome=%+v status=%d", outcome, status)
	}
	sent := capture.all()
	if len(sent) != 1 {
		t.Fatalf("SMTP accepted %d messages, want 1", len(sent))
	}
	message := sent[0]
	if len(message.to) != 1 || message.to[0] != "customer@example.test" {
		t.Fatalf("SMTP recipients=%v", message.to)
	}
	for _, want := range []string{"Subject: Our opening hours", "In-Reply-To: <customer-1@example.test>", "We are open weekdays from 9 am to 5 pm."} {
		if !strings.Contains(message.body, want) {
			t.Errorf("SMTP message missing %q:\n%s", want, message.body)
		}
	}
	var state, storedBody string
	var aiGenerated bool
	if err := f.Pool.QueryRow(ctx, `SELECT delivery_status,body_text,ai_generated FROM messages WHERE org_id=$1::uuid AND client_request_id=$2::uuid`, orgID, requestID).Scan(&state, &storedBody, &aiGenerated); err != nil {
		t.Fatal(err)
	}
	if state != "accepted_by_provider" || storedBody != "We are open weekdays from 9 am to 5 pm." || aiGenerated {
		t.Fatalf("stored reply state=%s body=%q ai_generated=%t", state, storedBody, aiGenerated)
	}
}

func TestIntegrationEmailReplyTemplateUpdateIsValidatedAndWorkspaceScoped(t *testing.T) {
	f := dbtest.New(t)
	cfg := config.Config{Mode: config.ModeDevelopment, BaseURL: "https://inquiry.test", Files: config.Files{Root: t.TempDir()}}
	server := newIntegrationServer(t, f.DB, cfg)
	api := httptest.NewServer(server.Handler())
	t.Cleanup(api.Close)
	client := newClient(t, api.URL)
	session := createWorkspace(t, client, uniqueEmail(t, "template-owner"), "Owner", unique(t, "Template workspace"))
	orgID := session.Workspaces[0].ID
	path := func(templateID string) string {
		return "/api/email-reply-templates/" + templateID + "?org=" + orgID
	}

	var first, second idResponse
	if status := client.do(http.MethodPost, "/api/email-reply-templates?org="+orgID, map[string]string{"label": "Opening hours", "subject": "Hours", "body_text": "We open at 9."}, &first); status != http.StatusCreated {
		t.Fatalf("create first reply status=%d", status)
	}
	if status := client.do(http.MethodPost, "/api/email-reply-templates?org="+orgID, map[string]string{"label": "Billing", "subject": "Billing", "body_text": "Contact billing."}, &second); status != http.StatusCreated {
		t.Fatalf("create second reply status=%d", status)
	}

	updated := map[string]string{"label": "Business hours", "subject": "Our business hours", "body_text": "We open at 8."}
	if status := client.do(http.MethodPut, path(first.ID), updated, nil); status != http.StatusOK {
		t.Fatalf("update reply status=%d", status)
	}
	var replies []emailReplyTemplate
	if status := client.do(http.MethodGet, "/api/email-reply-templates?org="+orgID, nil, &replies); status != http.StatusOK || len(replies) != 2 {
		t.Fatalf("list replies status=%d replies=%+v", status, replies)
	}
	var got *emailReplyTemplate
	for index := range replies {
		if replies[index].ID == first.ID {
			got = &replies[index]
		}
	}
	if got == nil || got.Label != updated["label"] || got.Subject != updated["subject"] || got.Body != updated["body_text"] {
		t.Fatalf("updated reply=%+v, want %+v", got, updated)
	}

	if status := client.do(http.MethodPut, path(first.ID), map[string]string{"label": "Billing", "subject": "", "body_text": "Duplicate label."}, nil); status != http.StatusConflict {
		t.Fatalf("duplicate label update status=%d, want %d", status, http.StatusConflict)
	}
	if status := client.do(http.MethodPut, path(first.ID), map[string]string{"label": "Bad", "subject": "", "body_text": "  "}, nil); status != http.StatusBadRequest {
		t.Fatalf("invalid update status=%d, want %d", status, http.StatusBadRequest)
	}
	if status := client.do(http.MethodPut, path(ids.New()), updated, nil); status != http.StatusNotFound {
		t.Fatalf("missing template update status=%d, want %d", status, http.StatusNotFound)
	}

	other := newClient(t, api.URL)
	otherSession := createWorkspace(t, other, uniqueEmail(t, "other-owner"), "Other owner", unique(t, "Other workspace"))
	otherOrgID := otherSession.Workspaces[0].ID
	var foreign idResponse
	if status := other.do(http.MethodPost, "/api/email-reply-templates?org="+otherOrgID, map[string]string{"label": "Foreign", "subject": "", "body_text": "Other workspace."}, &foreign); status != http.StatusCreated {
		t.Fatalf("create foreign reply status=%d", status)
	}
	if status := client.do(http.MethodPut, path(foreign.ID), updated, nil); status != http.StatusNotFound {
		t.Fatalf("cross-workspace update status=%d, want %d", status, http.StatusNotFound)
	}
}
