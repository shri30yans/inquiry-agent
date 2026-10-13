package whatsappcloud

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
)

// acceptedBody is a real Cloud API success answer: the wamid it assigned, plus the
// contact it resolved the input number to.
const acceptedBody = `{
	"messaging_product": "whatsapp",
	"contacts": [{"input": "919876543210", "wa_id": "919876543210"}],
	"messages": [{"id": "wamid.HBgNMTU4MzI1OTU0MjUZABEYAgUGNjFjMDE=", "message_status": "accepted"}]
}`

func decodeBody(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("request body is not JSON: %v\n%s", err, raw)
	}
	return m
}

func sendWith(t *testing.T, a *Adapter, acct messaging.Account, creds messaging.Credentials, msg messaging.OutboundMessage) (messaging.SendResult, error) {
	t.Helper()
	return a.Send(context.Background(), acct, creds, msg)
}

func TestSendAcceptedByProvider(t *testing.T) {
	a, rt := testAdapter(t, ok(acceptedBody))
	res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("Your invoice is ready."))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if res.State != messaging.SendStateAcceptedByProvider {
		t.Fatalf("state = %q, want accepted_by_provider", res.State)
	}
	if res.ProviderMessageID != "wamid.HBgNMTU4MzI1OTU0MjUZABEYAgUGNjFjMDE=" {
		t.Errorf("provider message id = %q", res.ProviderMessageID)
	}
	// The recipient comes back from the provider, not from the caller's input:
	// storing what Meta resolved is what lets a later status webhook be matched.
	if res.Recipient.ProviderID != testWaID || res.Recipient.Address != testNumber {
		t.Errorf("recipient = %+v", res.Recipient)
	}

	req := rt.lastRequest()
	if req.Method != "POST" {
		t.Errorf("method = %s", req.Method)
	}
	want := "https://graph.facebook.com/v26.0/" + testPhoneID + "/messages"
	if req.URL.String() != want {
		t.Errorf("url = %q, want %q", req.URL, want)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer "+testToken {
		t.Errorf("authorization = %q", got)
	}
	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("content type = %q", got)
	}

	body := decodeBody(t, rt.lastBody())
	if body["messaging_product"] != messagingProduct {
		t.Errorf("body messaging_product = %v", body["messaging_product"])
	}
	if body["recipient_type"] != "individual" {
		t.Errorf("body recipient_type = %v, want individual", body["recipient_type"])
	}
	if body["to"] != testWaID {
		t.Errorf("body to = %v, want the wa_id form with no plus", body["to"])
	}
	if body["type"] != "text" {
		t.Errorf("body type = %v", body["type"])
	}
	text, _ := body["text"].(map[string]any)
	if text["body"] != "Your invoice is ready." {
		t.Errorf("text.body = %v", text["body"])
	}
	// A payload the message does not carry must not appear: Meta reads a stray
	// image or template key as a second attachment and refuses the request.
	for _, absent := range []string{"image", "video", "audio", "document", "sticker", "template", "context"} {
		if _, present := body[absent]; present {
			t.Errorf("a text send should not serialize %q", absent)
		}
	}
}

func TestSendQuotesWithContextNotReplyTo(t *testing.T) {
	a, rt := testAdapter(t, ok(acceptedBody))
	msg := sendText("Yes, that one.")
	msg.ReplyToProviderMessageID = "wamid.INBOUND123"
	if _, err := sendWith(t, a, testAccount(), testCredentials(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
	body := decodeBody(t, rt.lastBody())
	ctx, _ := body["context"].(map[string]any)
	if ctx == nil || ctx["message_id"] != "wamid.INBOUND123" {
		t.Fatalf("context = %v, want the quoted wamid under context.message_id", body["context"])
	}
	if _, present := body["reply_to"]; present {
		t.Error("reply_to is not the Cloud API key and must never be sent")
	}
}

func TestSendMediaUsesIDXorLink(t *testing.T) {
	a, rt := testAdapter(t, ok(acceptedBody), ok(acceptedBody))
	acct, creds := testAccount(), testCredentials()

	if _, err := sendWith(t, a, acct, creds, messaging.OutboundMessage{
		To:    messaging.Contact{ProviderID: testWaID},
		Text:  "Photo of the part",
		Media: &messaging.MediaRef{Kind: messaging.MediaImage, ID: "544412345678901", Caption: "ignored"},
	}); err != nil {
		t.Fatalf("send by id: %v", err)
	}
	byID := decodeBody(t, rt.bodies[0])
	image, _ := byID["image"].(map[string]any)
	if image["id"] != "544412345678901" {
		t.Fatalf("image = %v", byID["image"])
	}
	if _, link := image["link"]; link {
		t.Errorf("an id-referenced media also serialized a link: %v", image)
	}
	// The free text rides along as the caption, which is the only way a media send
	// can carry a sentence.
	if image["caption"] != "Photo of the part" {
		t.Errorf("caption = %v, want the outbound text", image["caption"])
	}

	if _, err := sendWith(t, a, acct, creds, messaging.OutboundMessage{
		To:    messaging.Contact{ProviderID: testWaID},
		Media: &messaging.MediaRef{Kind: messaging.MediaDocument, Link: "https://files.example.test/invoice.pdf", Filename: "invoice.pdf", MimeType: "application/pdf"},
	}); err != nil {
		t.Fatalf("send by link: %v", err)
	}
	byLink := decodeBody(t, rt.bodies[1])
	doc, _ := byLink["document"].(map[string]any)
	if doc["link"] != "https://files.example.test/invoice.pdf" || doc["filename"] != "invoice.pdf" || doc["mime_type"] != "application/pdf" {
		t.Fatalf("document = %v", byLink["document"])
	}
	if _, id := doc["id"]; id {
		t.Errorf("a link-referenced media also serialized an id: %v", doc)
	}
	if byLink["type"] != "document" {
		t.Errorf("type = %v", byLink["type"])
	}
}

func TestSendTemplateCarriesComponents(t *testing.T) {
	a, rt := testAdapter(t, ok(acceptedBody))
	msg := messaging.OutboundMessage{
		To: messaging.Contact{ProviderID: testWaID},
		Template: &messaging.Template{
			Name:           "invoice_available",
			Language:       "en_US",
			BodyParameters: []string{"ACME-42"},
			Header:         &messaging.MediaRef{Kind: messaging.MediaImage, ID: "54441"},
		},
	}
	if _, err := sendWith(t, a, testAccount(), testCredentials(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
	tmpl := decodeBody(t, rt.lastBody())["template"].(map[string]any)
	if tmpl["name"] != "invoice_available" {
		t.Errorf("template = %v", tmpl)
	}
	if lang, _ := tmpl["language"].(map[string]any); lang["code"] != "en_US" {
		t.Errorf("language = %v", tmpl["language"])
	}
	comps, _ := tmpl["components"].([]any)
	if len(comps) != 2 {
		t.Fatalf("components = %v, want a header and a body", tmpl["components"])
	}
	header, _ := comps[0].(map[string]any)
	if header["type"] != "header" {
		t.Errorf("first component = %v", header)
	}
	body, _ := comps[1].(map[string]any)
	if body["type"] != "body" {
		t.Errorf("second component = %v", body)
	}
	params, _ := body["parameters"].([]any)
	if len(params) != 1 {
		t.Fatalf("body parameters = %v", body["parameters"])
	}
	p0, _ := params[0].(map[string]any)
	if p0["type"] != "text" || p0["text"] != "ACME-42" {
		t.Errorf("parameter = %v", p0)
	}
}

func TestSendRejectsBeforeTheTransport(t *testing.T) {
	// Every case here must fail without a request: a body the adapter refuses to
	// build is a message Meta never saw, so the caller may retry without
	// reconciling a duplicate.
	cases := []struct {
		name string
		msg  messaging.OutboundMessage
		want string
	}{
		{
			name: "no payload",
			msg:  messaging.OutboundMessage{To: messaging.Contact{ProviderID: testWaID}},
			want: "needs text, media or a template",
		},
		{
			name: "template with free text",
			msg: messaging.OutboundMessage{
				To:       messaging.Contact{ProviderID: testWaID},
				Text:     "hand written",
				Template: &messaging.Template{Name: "invoice_available", Language: "en_US"},
			},
			want: "carries no free text",
		},
		{
			name: "media without id or link",
			msg: messaging.OutboundMessage{
				To:    messaging.Contact{ProviderID: testWaID},
				Media: &messaging.MediaRef{Kind: messaging.MediaImage},
			},
			want: "either a provider media id or a publicly reachable link",
		},
		{
			name: "media with both id and link",
			msg: messaging.OutboundMessage{
				To:    messaging.Contact{ProviderID: testWaID},
				Media: &messaging.MediaRef{Kind: messaging.MediaImage, ID: "1", Link: "https://example.test/a.png"},
			},
			want: "set exactly one",
		},
		{
			name: "unsupported media kind",
			msg: messaging.OutboundMessage{
				To:    messaging.Contact{ProviderID: testWaID},
				Media: &messaging.MediaRef{Kind: messaging.MediaKind("text"), ID: "1"},
			},
			want: "not one of image, video, audio, document or sticker",
		},
		{
			name: "text over the ceiling",
			msg:  sendText(strings.Repeat("x", 50)),
			want: "over the 32 byte text ceiling",
		},
		{
			name: "template without a name",
			msg: messaging.OutboundMessage{
				To:       messaging.Contact{ProviderID: testWaID},
				Template: &messaging.Template{Language: "en_US"},
			},
			want: "approved template name",
		},
		{
			name: "template without a language",
			msg: messaging.OutboundMessage{
				To:       messaging.Contact{ProviderID: testWaID},
				Template: &messaging.Template{Name: "invoice_available"},
			},
			want: "needs a language code",
		},
		{
			name: "template header of the wrong kind",
			msg: messaging.OutboundMessage{
				To: messaging.Contact{ProviderID: testWaID},
				Template: &messaging.Template{
					Name: "invoice_available", Language: "en_US",
					Header: &messaging.MediaRef{Kind: messaging.MediaAudio, ID: "1"},
				},
			},
			want: "must be image, video or document",
		},
		{
			name: "recipient is not a number",
			msg: messaging.OutboundMessage{
				To:   messaging.Contact{Address: "customer@example.test"},
				Text: "hello",
			},
			want: "not a usable phone number",
		},
	}

	for _, c := range cases {
		// A ceiling this low is the point: the bound must be enforced by the adapter,
		// with a message that names it, rather than by a provider error that does not.
		a, rt := testAdapterWithDeps(t, messaging.Deps{Limits: messaging.Limits{MaxTextBytes: 32}}, ok(acceptedBody))
		res, err := sendWith(t, a, testAccount(), testCredentials(), c.msg)
		if !errors.Is(err, messaging.ErrNotSubmitted) {
			t.Errorf("%s: error = %v, want ErrNotSubmitted", c.name, err)
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error = %v, want it to mention %q", c.name, err, c.want)
		}
		// The state must say rejected, not sit at the zero value: Unknown here would
		// send the caller off to reconcile a send that never left the process.
		if res.State != messaging.SendStateRejected {
			t.Errorf("%s: state = %q, want rejected", c.name, res.State)
		}
		if len(rt.reqs) != 0 {
			t.Errorf("%s: refused locally but still made %d request(s)", c.name, len(rt.reqs))
		}
	}
}

func TestSendBadSettingsFailsWithoutRequesting(t *testing.T) {
	acct := testAccount()
	acct.Settings = []byte(`{"waba_id":"` + testWABAID + `"}`)
	a, rt := testAdapter(t, ok(acceptedBody))
	res, err := sendWith(t, a, acct, testCredentials(), sendText("hello"))
	if err == nil || !strings.Contains(err.Error(), "phone_number_id is required") {
		t.Fatalf("error = %v", err)
	}
	if res.State != messaging.SendStateRejected {
		t.Errorf("state = %q", res.State)
	}
	if len(rt.reqs) != 0 {
		t.Errorf("an unconfigured account still reached the transport %d time(s)", len(rt.reqs))
	}
}

func TestSendWithoutAccessTokenNamesTheCredential(t *testing.T) {
	a, rt := testAdapter(t, ok(acceptedBody))
	res, err := sendWith(t, a, testAccount(), messaging.Credentials{}, sendText("hello"))
	if err == nil {
		t.Fatal("a send with no token succeeded")
	}
	var ce *messaging.ConnectionError
	if !errors.As(err, &ce) || ce.Problem != messaging.ProblemCredentials {
		t.Fatalf("error = %v, want a credentials problem", err)
	}
	if res.State != messaging.SendStateRejected {
		t.Errorf("state = %q", res.State)
	}
	if len(rt.reqs) != 0 {
		t.Error("an unauthorized send still reached the transport")
	}
}

func TestSendRefusalCarriesTheProviderCode(t *testing.T) {
	body := `{"error":{"message":"Error validating parameter. Failed case: to. Reason: Invalid phone number","type":"OAuthException","code":131026,"fbtrace_id":"AbCdEf"}}`
	a, _ := testAdapter(t, refused(400, body))
	res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("hello"))
	// A refusal is an answer, not a transport fault: it arrives in the result and
	// leaves err nil, so the job layer fails the attempt instead of requeuing it.
	if err != nil {
		t.Fatalf("a provider refusal should not surface as an error: %v", err)
	}
	if res.State != messaging.SendStateRejected {
		t.Fatalf("state = %q, want rejected", res.State)
	}
	if res.ProviderErrorCode != 131026 {
		t.Errorf("provider error code = %d, want 131026", res.ProviderErrorCode)
	}
	if !strings.Contains(res.Detail, "Invalid phone number") {
		t.Errorf("detail = %q", res.Detail)
	}
}

func TestSendRateLimitedIsRetryable(t *testing.T) {
	a, _ := testAdapter(t, refused(429, `{"error":{"message":"Too many requests","type":"OAuthException","code":131047}}`))
	res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("hello"))
	// A quota answer is not a defect in the message, so it travels as an error the
	// job layer requeues with backoff rather than one it fails.
	if !errors.Is(err, messaging.ErrRateLimited) {
		t.Fatalf("error = %v, want messaging.ErrRateLimited", err)
	}
	if errors.Is(err, messaging.ErrDeliveryUnknown) {
		t.Error("a rate limit must not be reported as an unknown delivery")
	}
	if res.State != messaging.SendStateRejected {
		t.Errorf("state = %q", res.State)
	}
	if res.ProviderErrorCode != 131047 {
		t.Errorf("code = %d", res.ProviderErrorCode)
	}
}

func TestSendServerErrorsAreUnknown(t *testing.T) {
	// A 5xx means Meta answered with a failure, but the message may already have
	// been queued when it did. Reporting rejection here is what produces the
	// duplicate message, so the only honest answer is unknown.
	for _, status := range []int{500, 502, 503} {
		a, _ := testAdapter(t, refused(status, `{"error":{"message":"Unexpected error","type":"OAuthException","code":5512}}`))
		res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("hello"))
		if !errors.Is(err, messaging.ErrDeliveryUnknown) {
			t.Errorf("HTTP %d: error = %v, want ErrDeliveryUnknown", status, err)
		}
		if res.State != messaging.SendStateUnknown {
			t.Errorf("HTTP %d: state = %q, want unknown", status, res.State)
		}
	}
}

func TestSendDroppedConnectionIsUnknown(t *testing.T) {
	cases := map[string]error{
		"eof after body":         io.EOF,
		"unexpected eof":         io.ErrUnexpectedEOF,
		"write failure":          &net.OpError{Op: "write", Err: errors.New("broken pipe")},
		"deadline while waiting": context.DeadlineExceeded,
		"wrapped deadline":       fmt.Errorf("whatsappcloud: read response: %w", context.DeadlineExceeded),
	}
	for name, failure := range cases {
		a, _ := testAdapter(t, failed(failure))
		res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("hello"))
		if !errors.Is(err, messaging.ErrDeliveryUnknown) {
			t.Errorf("%s: error = %v, want ErrDeliveryUnknown", name, err)
		}
		if res.State != messaging.SendStateUnknown {
			t.Errorf("%s: state = %q, want unknown", name, res.State)
		}
		// The reconcile path needs something to look the delivery up by, so the
		// unknown result must still carry whatever identity the send had.
		if errors.Is(err, messaging.ErrNotSubmitted) {
			t.Errorf("%s: also reported as not submitted", name)
		}
	}
}

func TestSendConnectionThatNeverOpenedIsRetryable(t *testing.T) {
	// DNS failure and a refused socket provably sent nothing, so a retry cannot
	// duplicate a message. This is the half of the classification that keeps
	// ErrDeliveryUnknown meaningful by not swallowing it.
	cases := map[string]error{
		"dns":     &net.DNSError{Err: "no such host", Name: "graph.facebook.com"},
		"refused": &net.OpError{Op: "dial", Err: errors.New("connection refused")},
		// HostnameError.Error() reads the certificate, so the fixture carries one:
		// a nil here would panic inside the standard library instead of exercising
		// the classification.
		"host mismatch": &x509.HostnameError{
			Certificate: &x509.Certificate{DNSNames: []string{"other.example"}},
			Host:        "graph.facebook.com",
		},
		"self signed": &x509.UnknownAuthorityError{},
	}
	for name, failure := range cases {
		a, _ := testAdapter(t, failed(failure))
		res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("hello"))
		if !errors.Is(err, messaging.ErrNotSubmitted) {
			t.Errorf("%s: error = %v, want ErrNotSubmitted", name, err)
		}
		if errors.Is(err, messaging.ErrDeliveryUnknown) {
			t.Errorf("%s: also reported as unknown delivery", name)
		}
		if res.State != messaging.SendStateRejected {
			t.Errorf("%s: state = %q, want rejected", name, res.State)
		}
	}
}

func TestSendSuccessWithoutMessageIDIsUnknown(t *testing.T) {
	// No wamid means no webhook can ever be matched to this send, so claiming
	// acceptance would be a delivery promise the platform cannot keep.
	a, _ := testAdapter(t, ok(`{"messaging_product":"whatsapp","contacts":[],"messages":[]}`))
	res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("hello"))
	if !errors.Is(err, messaging.ErrDeliveryUnknown) {
		t.Fatalf("error = %v", err)
	}
	if res.State != messaging.SendStateUnknown {
		t.Errorf("state = %q", res.State)
	}
	if !strings.Contains(res.Detail, "no message id") {
		t.Errorf("detail = %q", res.Detail)
	}
}

func TestSendUnparseableSuccessIsUnknown(t *testing.T) {
	a, _ := testAdapter(t, refused(200, `<html>gateway accepted</html>`))
	res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("hello"))
	if !errors.Is(err, messaging.ErrDeliveryUnknown) {
		t.Fatalf("error = %v", err)
	}
	if res.State != messaging.SendStateUnknown {
		t.Errorf("state = %q", res.State)
	}
}

func TestSendRedactsCredentialsTheProviderEchoes(t *testing.T) {
	// Provider error text is untrusted and can quote the request back, so the
	// bearer form that would leak a token must not survive into SendResult.Detail.
	echo := `{"error":{"message":"retry with Authorization: Bearer ` + testToken + `","type":"OAuthException","code":190}}`
	a, _ := testAdapter(t, refused(400, echo))
	res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("hello"))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if strings.Contains(res.Detail, testToken) {
		t.Errorf("detail leaked the access token: %q", res.Detail)
	}
	if !strings.Contains(res.Detail, "[redacted]") {
		t.Errorf("detail was not redacted: %q", res.Detail)
	}
}

func TestSendUsesCallerContextCancellation(t *testing.T) {
	// A cancellation that lands after the body left is indistinguishable from a
	// dropped answer, and the conservative reading is the one that protects the
	// customer from a second message.
	ctx, cancel := context.WithCancel(context.Background())
	a, _ := testAdapter(t, failed(context.Canceled))
	cancel()
	res, err := a.Send(ctx, testAccount(), testCredentials(), sendText("hello"))
	if !errors.Is(err, messaging.ErrDeliveryUnknown) {
		t.Fatalf("error = %v, want ErrDeliveryUnknown", err)
	}
	if res.State == messaging.SendStateAcceptedByProvider {
		t.Errorf("state = %q after cancellation", res.State)
	}
}

func TestSendOversizedResponseIsNotTrusted(t *testing.T) {
	// The ceiling bounds memory, and an answer the adapter could not read in full
	// cannot prove a delivery.
	deps := messaging.Deps{Limits: messaging.Limits{MaxResponseBytes: 32}}
	a, _ := testAdapterWithDeps(t, deps, refused(200, acceptedBody))
	res, err := sendWith(t, a, testAccount(), testCredentials(), sendText("hello"))
	if !errors.Is(err, messaging.ErrDeliveryUnknown) {
		t.Fatalf("error = %v, want ErrDeliveryUnknown for a truncated answer", err)
	}
	if res.State != messaging.SendStateUnknown {
		t.Errorf("state = %q", res.State)
	}
}
