package whatsappcloud

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
)

const appSecret = "abc123-application-secret"

func sign(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return signaturePrefix + hex.EncodeToString(mac.Sum(nil))
}

// wrapValue puts one change value inside the envelope Meta delivers, so a test can
// focus on the item under decode rather than on boilerplate.
func wrapValue(value string) []byte {
	return []byte(`{"object":"whatsapp_business_account","entry":[{"id":"` + testWABAID +
		`","changes":[{"field":"messages","value":` + value + `}]}]}`)
}

func mustEvent(t *testing.T, body []byte) messaging.WebhookEvent {
	t.Helper()
	a, _ := testAdapter(t)
	batch, err := a.DecodeWebhook(context.Background(), body)
	if err != nil {
		t.Fatalf("DecodeWebhook: %v", err)
	}
	if len(batch.Events) != 1 {
		t.Fatalf("events = %d, want 1 (note: %q, ignored: %d)", len(batch.Events), batch.Note, batch.Ignored)
	}
	return batch.Events[0]
}

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[]}`)
	a, _ := testAdapter(t)

	if err := a.VerifySignature(body, sign(body, appSecret), appSecret); err != nil {
		t.Fatalf("a genuine delivery failed verification: %v", err)
	}

	cases := []struct {
		name     string
		body     []byte
		header   string
		secret   string
		wantPart string
	}{
		{
			name:     "body edited after signing",
			body:     []byte(`{"object":"whatsapp_business_account","entry":[{"id":"evil"}]}`),
			header:   sign(body, appSecret),
			secret:   appSecret,
			wantPart: "does not match",
		},
		{
			name:     "wrong secret",
			body:     body,
			header:   sign(body, "some-other-secret"),
			secret:   appSecret,
			wantPart: "does not match",
		},
		{
			name:     "no header",
			body:     body,
			header:   "",
			secret:   appSecret,
			wantPart: "no signature header",
		},
		{
			name:     "sha1 subscription",
			body:     body,
			header:   "sha1=" + hex.EncodeToString(make([]byte, 20)),
			secret:   appSecret,
			wantPart: "must be prefixed",
		},
		{
			name:     "digest not hexadecimal",
			body:     body,
			header:   signaturePrefix + "not-hex-at-all",
			secret:   appSecret,
			wantPart: "not hexadecimal",
		},
		{
			name:     "digest too short",
			body:     body,
			header:   signaturePrefix + hex.EncodeToString(make([]byte, sha256.Size-1)),
			secret:   appSecret,
			wantPart: "want 32",
		},
		{
			name:     "empty body",
			body:     nil,
			header:   sign([]byte{}, appSecret),
			secret:   appSecret,
			wantPart: "empty body",
		},
		{
			name:     "no application secret configured",
			body:     body,
			header:   sign(body, appSecret),
			secret:   "   ",
			wantPart: "cannot be verified",
		},
	}
	for _, c := range cases {
		if err := a.VerifySignature(c.body, c.header, c.secret); err == nil {
			t.Errorf("%s: verification accepted the delivery", c.name)
		} else if !strings.Contains(err.Error(), c.wantPart) {
			t.Errorf("%s: error = %v, want it to mention %q", c.name, err, c.wantPart)
		}
	}
}

func TestVerifySignatureBoundsTheBody(t *testing.T) {
	a, _ := testAdapterWithDeps(t, messaging.Deps{Limits: messaging.Limits{MaxWebhookBodyBytes: 64}})
	body := []byte(strings.Repeat("a", 65))
	err := a.VerifySignature(body, sign(body, appSecret), appSecret)
	if err == nil || !strings.Contains(err.Error(), "over the 64 byte ceiling") {
		t.Fatalf("error = %v, want the size ceiling to refuse first", err)
	}
}

func TestVerifyChallenge(t *testing.T) {
	a, _ := testAdapter(t)
	challenge, err := a.VerifyChallenge("subscribe", "1158201447458178", "my-verify-token", "my-verify-token")
	if err != nil {
		t.Fatalf("handshake: %v", err)
	}
	// The challenge must come back verbatim: Meta compares the echoed value, so a
	// rewritten one leaves the subscription unverified.
	if challenge != "1158201447458178" {
		t.Errorf("challenge = %q", challenge)
	}

	cases := []struct {
		name       string
		mode       string
		challenge  string
		got        string
		configured string
		wantPart   string
		problem    messaging.ConnectionProblem
	}{
		{
			name: "token mismatch", mode: "subscribe", challenge: "42",
			got: "other-token", configured: "my-verify-token",
			wantPart: "does not match", problem: messaging.ProblemCredentials,
		},
		{
			name: "wrong mode", mode: "unsubscribe", challenge: "42",
			got: "my-verify-token", configured: "my-verify-token",
			wantPart: `not "subscribe"`, problem: messaging.ProblemUnsupported,
		},
		{
			name: "no challenge to echo", mode: "subscribe", challenge: "",
			got: "my-verify-token", configured: "my-verify-token",
			wantPart: "no challenge", problem: messaging.ProblemUnsupported,
		},
		{
			name: "account has no stored token", mode: "subscribe", challenge: "42",
			got: "my-verify-token", configured: "",
			wantPart: "no webhook verify token", problem: messaging.ProblemUnsupported,
		},
	}
	for _, c := range cases {
		echoed, err := a.VerifyChallenge(c.mode, c.challenge, c.got, c.configured)
		if echoed != "" {
			t.Errorf("%s: echoed a challenge anyway: %q", c.name, echoed)
		}
		var ce *messaging.ConnectionError
		if !errors.As(err, &ce) {
			t.Errorf("%s: error = %v, want a classified ConnectionError", c.name, err)
			continue
		}
		if ce.Problem != c.problem {
			t.Errorf("%s: problem = %q, want %q", c.name, ce.Problem, c.problem)
		}
		if !strings.Contains(ce.Detail, c.wantPart) {
			t.Errorf("%s: detail = %q, want it to mention %q", c.name, ce.Detail, c.wantPart)
		}
	}
}

func TestDecodeInboundText(t *testing.T) {
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"display_phone_number": "15551234567", "phone_number_id": "` + testPhoneID + `"},
		"contacts": [{"profile": {"name": "Priya Sharma"}, "wa_id": "` + testWaID + `"}],
		"messages": [{
			"from": "` + testWaID + `",
			"id": "wamid.HBgNMTU4MzI1OTU0MjUZABEYAgUGNjFjMDE=",
			"timestamp": "1747036800",
			"type": "text",
			"text": {"body": "Do you have the 12mm bracket in stock?"},
			"context": {"id": "wamid.AGENTREPLY1", "replied_to_message_type": "text"},
			"metadata": {
				"conversation": {"id": "a1b2c3d4e5f6", "origin": {"type": "user"}, "expiration_timestamp": "1747123200"},
				"display_phone_number": "15551234567",
				"phone_number_id": "` + testPhoneID + `"
			}
		}]
	}`)

	event := mustEvent(t, body)
	if event.Type != eventMessageReceived {
		t.Errorf("type = %q", event.Type)
	}
	// The provider gives no per-delivery id, so the synthesized key is what
	// provider_events dedupes on: a redelivery must collapse, not double-post.
	if event.DeliveryID != "wamid.HBgNMTU4MzI1OTU0MjUZABEYAgUGNjFjMDE=:received" {
		t.Errorf("delivery id = %q", event.DeliveryID)
	}

	msg := event.Message
	if msg == nil {
		t.Fatal("event carries no message")
	}
	if msg.Kind != messaging.MessageText {
		t.Errorf("kind = %q", msg.Kind)
	}
	if msg.Text != "Do you have the 12mm bracket in stock?" {
		t.Errorf("text = %q", msg.Text)
	}
	if msg.ConversationID != "a1b2c3d4e5f6" {
		t.Errorf("conversation id = %q, want the provider thread id", msg.ConversationID)
	}
	if msg.From.ProviderID != testWaID || msg.From.Address != testNumber {
		t.Errorf("from = %+v, want both the wa_id and the E.164 form", msg.From)
	}
	if msg.From.DisplayName != "Priya Sharma" {
		t.Errorf("display name = %q, want the address-book entry indexed by wa_id", msg.From.DisplayName)
	}
	if msg.To.ProviderID != testPhoneID {
		t.Errorf("to = %+v, want the business phone number id", msg.To)
	}
	if msg.ReplyToProviderMessageID != "wamid.AGENTREPLY1" {
		t.Errorf("reply to = %q", msg.ReplyToProviderMessageID)
	}
	want := time.Unix(1747036800, 0).UTC()
	if !msg.Timestamp.Equal(want) {
		t.Errorf("timestamp = %v, want %v", msg.Timestamp, want)
	}
	if msg.ParseNote != "" {
		t.Errorf("parse note = %q on a clean payload", msg.ParseNote)
	}
	// The stored payload must be the provider's own JSON for this item, not a
	// re-encoding: provider_events keeps what this build does not read yet.
	if !json.Valid(event.Payload) || !strings.Contains(string(event.Payload), "expiration_timestamp") {
		t.Errorf("payload was not kept verbatim: %s", event.Payload)
	}
}

func TestDecodeConversationFallsBackToTheNumber(t *testing.T) {
	// Meta has moved the conversation object between API versions. Threading cannot
	// depend on it: without one, the customer's own number is the thread.
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": [{"from": "` + testWaID + `", "id": "wamid.1", "timestamp": "1747036800", "type": "text", "text": {"body": "hi"}}]
	}`)
	event := mustEvent(t, body)
	if event.Message.ConversationID != "wa_id:"+testWaID {
		t.Errorf("conversation id = %q, want the wa_id fallback", event.Message.ConversationID)
	}
}

func TestDecodeImageCarriesCaptionAsText(t *testing.T) {
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": [{
			"from": "` + testWaID + `", "id": "wamid.PHOTO1", "timestamp": "1747036800", "type": "image",
			"image": {"id": "544412345678901", "mime_type": "image/jpeg", "sha256": "j5Yh9x9vJ0m8Q==", "file_size": "41816"}
		}]
	}`)
	event := mustEvent(t, body)
	msg := event.Message
	if msg.Kind != messaging.MessageImage {
		t.Errorf("kind = %q", msg.Kind)
	}
	if msg.Text != "" {
		t.Errorf("text = %q on a photo with no caption", msg.Text)
	}
	if msg.Media == nil {
		t.Fatal("no media reference")
	}
	if msg.Media.ID != "544412345678901" || msg.Media.MimeType != "image/jpeg" || msg.Media.SHA256 != "j5Yh9x9vJ0m8Q==" {
		t.Errorf("media = %+v", msg.Media)
	}
	// Meta has shipped file_size as a quoted decimal: refusing it would fail the
	// whole delivery over a type.
	if msg.Media.SizeBytes != 41816 {
		t.Errorf("size = %d, want the quoted decimal parsed", msg.Media.SizeBytes)
	}
	if msg.Media.Link != "" {
		t.Error("an inbound media must not carry a download link; the id is re-minted per fetch")
	}
}

func TestDecodeCaptionBecomesTheMessageText(t *testing.T) {
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": [{
			"from": "` + testWaID + `", "id": "wamid.PHOTO2", "timestamp": "1747036800", "type": "image",
			"image": {"id": "54441", "mime_type": "image/png", "caption": "Is this the model you stock?", "file_size": 41816},
			"metadata": {"phone_number_id": "` + testPhoneID + `"}
		}]
	}`)
	event := mustEvent(t, body)
	msg := event.Message
	if msg.Text != "Is this the model you stock?" {
		t.Errorf("text = %q, want the caption so an agent sees the question", msg.Text)
	}
	if msg.Media.Caption != "Is this the model you stock?" {
		t.Errorf("caption = %q", msg.Media.Caption)
	}
	if msg.Media.SizeBytes != 41816 {
		t.Errorf("size = %d, want the numeric form parsed", msg.Media.SizeBytes)
	}
}

func TestDecodeDocumentKeepsItsFilename(t *testing.T) {
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": [{
			"from": "` + testWaID + `", "id": "wamid.DOC1", "timestamp": "1747036800", "type": "document",
			"document": {"id": "9991", "filename": "site-survey.pdf", "mime_type": "application/pdf", "file_size": 200000}
		}]
	}`)
	msg := mustEvent(t, body).Message
	if msg.Kind != messaging.MessageDocument || msg.Media.Filename != "site-survey.pdf" {
		t.Errorf("kind = %q media = %+v", msg.Kind, msg.Media)
	}
}

func TestDecodeStatuses(t *testing.T) {
	// The same wamid producing sent, delivered and read must be three events, since
	// one that overwrote two would lose the delivery history the inbox shows.
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"statuses": [
			{"id": "wamid.SEND1", "recipient_id": "` + testWaID + `", "status": "sent", "timestamp": "1747036801"},
			{"id": "wamid.SEND1", "recipient_id": "` + testWaID + `", "status": "delivered", "timestamp": "1747036805"},
			{"id": "wamid.SEND1", "recipient_id": "` + testWaID + `", "status": "read", "timestamp": "1747036810"}
		]
	}`)
	a, _ := testAdapter(t)
	batch, err := a.DecodeWebhook(context.Background(), body)
	if err != nil {
		t.Fatalf("DecodeWebhook: %v", err)
	}
	if len(batch.Events) != 3 {
		t.Fatalf("events = %d, want 3: note %q", len(batch.Events), batch.Note)
	}
	wantStatus := []messaging.DeliveryStatus{messaging.StatusSent, messaging.StatusDelivered, messaging.StatusRead}
	wantColumn := []string{"accepted_by_provider", "delivered", "read"}
	for i, ev := range batch.Events {
		if ev.Status == nil {
			t.Fatalf("event %d has no status", i)
		}
		if ev.Status.Status != wantStatus[i] {
			t.Errorf("event %d status = %q, want %q", i, ev.Status.Status, wantStatus[i])
		}
		if got := ev.Status.Status.DeliveryStatusColumn(); got != wantColumn[i] {
			t.Errorf("event %d column = %q, want %q", i, got, wantColumn[i])
		}
		if ev.DeliveryID != "wamid.SEND1:"+string(wantStatus[i]) {
			t.Errorf("event %d delivery id = %q", i, ev.DeliveryID)
		}
		if ev.Type != eventMessageStatus {
			t.Errorf("event %d type = %q", i, ev.Type)
		}
		if ev.Status.ProviderMessageID != "wamid.SEND1" {
			t.Errorf("event %d refers to %q", i, ev.Status.ProviderMessageID)
		}
		if ev.Status.Recipient.Address != testNumber {
			t.Errorf("event %d recipient = %+v", i, ev.Status.Recipient)
		}
	}
}

func TestDecodeFailedStatusCarriesTheReason(t *testing.T) {
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"statuses": [{
			"id": "wamid.FAIL1", "recipient_id": "` + testWaID + `", "status": "failed", "timestamp": "1747036820",
			"errors": [{"code": 131021, "title": "Recipient phone number not in service", "message": "Message undeliverable"}]
		}]
	}`)
	st := mustEvent(t, body).Status
	if st.Status != messaging.StatusFailed {
		t.Errorf("status = %q", st.Status)
	}
	if st.ProviderErrorCode != 131021 || st.ProviderErrorTitle != "Recipient phone number not in service" {
		t.Errorf("code/title = %d/%q", st.ProviderErrorCode, st.ProviderErrorTitle)
	}
	if st.Detail != "Message undeliverable" {
		t.Errorf("detail = %q", st.Detail)
	}
}

func TestDecodeStatusPayloadReusesWebhookInterpretation(t *testing.T) {
	a, _ := testAdapter(t)
	status, err := a.DecodeStatusPayload(json.RawMessage(`{"id":"wamid.REPLAY","recipient_id":"` + testWaID + `","status":"failed","timestamp":"1747036820","errors":[{"code":131021,"title":"Recipient phone number not in service","message":"Message undeliverable"}]}`))
	if err != nil {
		t.Fatalf("DecodeStatusPayload: %v", err)
	}
	if status.ProviderMessageID != "wamid.REPLAY" || status.Status != messaging.StatusFailed || status.Timestamp.Unix() != 1747036820 {
		t.Fatalf("decoded status = %+v", status)
	}
	if status.ProviderErrorCode != 131021 || status.Detail != "Message undeliverable" {
		t.Fatalf("decoded failure details = (%d, %q)", status.ProviderErrorCode, status.Detail)
	}
	if _, err := a.DecodeStatusPayload(json.RawMessage(`{"status":"delivered"}`)); err == nil {
		t.Fatal("DecodeStatusPayload accepted a status without a provider message id")
	}
}

func TestDecodeUnrecognizedStatusWithErrorIsFailure(t *testing.T) {
	// A status word this build does not know, accompanied by an error, is still a
	// failure: leaving it as Other would strand the message in 'submitted' forever.
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"statuses": [{"id": "wamid.X1", "status": "expired", "errors": [{"code": 599, "title": "Message expired"}]}]
	}`)
	st := mustEvent(t, body).Status
	if st.Status != messaging.StatusFailed {
		t.Errorf("status = %q, want failed", st.Status)
	}
}

func TestDecodeUnrecognizedStatusWithoutErrorStaysOther(t *testing.T) {
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"statuses": [{"id": "wamid.X2", "status": "played"}]
	}`)
	st := mustEvent(t, body).Status
	// Other has no column value on purpose: an unmodelled answer is recorded in the
	// detail, never guessed onto a delivery state the schema must honour.
	if st.Status != messaging.StatusOther || st.Status.DeliveryStatusColumn() != "" {
		t.Errorf("status = %q column = %q", st.Status, st.Status.DeliveryStatusColumn())
	}
}

func TestDecodeIgnoresWhatItCannotTurnIntoAnEvent(t *testing.T) {
	// Each case is a change the adapter sees and declines. It must decline visibly
	// and without dropping the rest of the delivery: a silent skip is how a customer
	// message goes missing.
	cases := []struct{ name, value, wantNote string }{
		{
			name:     "another change field",
			value:    `{"messaging_product":"whatsapp"}`,
			wantNote: "",
		},
		{
			name:     "a reaction is about another message",
			value:    `{"messaging_product":"whatsapp","metadata":{"phone_number_id":"` + testPhoneID + `"},"messages":[{"from":"` + testWaID + `","id":"wamid.R1","type":"reaction","reaction":{"emoji":"👍","message_id":"wamid.OTHER"}}]}`,
			wantNote: "reaction",
		},
		{
			name:     "a message with no id cannot be deduplicated",
			value:    `{"messaging_product":"whatsapp","metadata":{"phone_number_id":"` + testPhoneID + `"},"messages":[{"from":"` + testWaID + `","type":"text","text":{"body":"orphan"}}]}`,
			wantNote: "no id",
		},
		{
			name:     "a status with no id cannot be matched",
			value:    `{"messaging_product":"whatsapp","metadata":{"phone_number_id":"` + testPhoneID + `"},"statuses":[{"status":"delivered"}]}`,
			wantNote: "no message id",
		},
		{
			name:     "an unknown payload type still becomes a message",
			value:    `{"messaging_product":"whatsapp","metadata":{"phone_number_id":"` + testPhoneID + `"},"messages":[{"from":"` + testWaID + `","id":"wamid.U1","type":"support","unknown":{"a":1}}]}`,
			wantNote: "not interpreted",
		},
	}

	for _, c := range cases {
		body := wrapValue(c.value)
		if c.name == "another change field" {
			body = []byte(`{"object":"whatsapp_business_account","entry":[{"id":"` + testWABAID +
				`","changes":[{"field":"account_updated","value":{"messaging_product":"whatsapp"}}]}]}`)
		}
		a, _ := testAdapter(t)
		batch, err := a.DecodeWebhook(context.Background(), body)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if c.wantNote == "" {
			if batch.Ignored != 1 || len(batch.Events) != 0 {
				t.Errorf("%s: ignored = %d events = %d", c.name, batch.Ignored, len(batch.Events))
			}
			if !strings.Contains(batch.Note, "account_updated") {
				t.Errorf("%s: note = %q", c.name, batch.Note)
			}
			continue
		}
		if !strings.Contains(batch.Note, c.wantNote) {
			t.Errorf("%s: note = %q, want it to mention %q", c.name, batch.Note, c.wantNote)
		}
		if c.name == "an unknown payload type still becomes a message" {
			// Not-interpreted content still lands as an event: dropping it would lose
			// the enquiry even though its body is unreadable.
			if len(batch.Events) != 1 || batch.Events[0].Message.Kind != messaging.MessageUnknown {
				t.Errorf("%s: events = %d", c.name, len(batch.Events))
			}
			if !strings.Contains(batch.Events[0].Message.ParseNote, "support") {
				t.Errorf("%s: parse note = %q", c.name, batch.Events[0].Message.ParseNote)
			}
		} else if len(batch.Events) != 0 {
			t.Errorf("%s: produced %d event(s), want none", c.name, len(batch.Events))
		}
	}
}

func TestDecodeOneBadItemDoesNotDropTheOthers(t *testing.T) {
	// A malformed message must not abort the batch: the second item here is a real
	// customer enquiry and losing it would be a silent data loss.
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": ["not-an-object", {"from": "` + testWaID + `", "id": "wamid.GOOD", "type": "text", "text": {"body": "still here"}}]
	}`)
	a, _ := testAdapter(t)
	batch, err := a.DecodeWebhook(context.Background(), body)
	if err != nil {
		t.Fatalf("DecodeWebhook: %v", err)
	}
	if batch.Ignored != 1 {
		t.Errorf("ignored = %d, want the malformed item counted", batch.Ignored)
	}
	if len(batch.Events) != 1 || batch.Events[0].Message.Text != "still here" {
		t.Fatalf("events = %+v", batch.Events)
	}
}

func TestDecodeDuplicateDeliveryIDDedupesInsideOneBatch(t *testing.T) {
	// Meta can repeat an item within one delivery; provider_events would take the
	// second on its unique key, so the adapter collapses it here instead.
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": [
			{"from": "` + testWaID + `", "id": "wamid.SAME", "type": "text", "text": {"body": "hi"}},
			{"from": "` + testWaID + `", "id": "wamid.SAME", "type": "text", "text": {"body": "hi"}}
		]
	}`)
	a, _ := testAdapter(t)
	batch, err := a.DecodeWebhook(context.Background(), body)
	if err != nil {
		t.Fatalf("DecodeWebhook: %v", err)
	}
	if len(batch.Events) != 1 || batch.Ignored != 1 {
		t.Fatalf("events = %d, ignored = %d, want 1 and 1", len(batch.Events), batch.Ignored)
	}
	if !strings.Contains(batch.Note, "duplicate event id") {
		t.Errorf("note = %q", batch.Note)
	}
}

func TestDecodeAccountKeysForAttribution(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[
		{"id":"9876543210","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"111"},"messages":[{"from":"1","id":"wamid.A","type":"text","text":{"body":"x"}}]}}]},
		{"id":"1111111111","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"222"},"messages":[{"from":"2","id":"wamid.B","type":"text","text":{"body":"y"}}]}}]}
	]}`)
	a, _ := testAdapter(t)
	batch, err := a.DecodeWebhook(context.Background(), body)
	if err != nil {
		t.Fatalf("DecodeWebhook: %v", err)
	}
	// Both the WABA id and the phone number id are keys the caller may resolve a
	// channel_accounts row by; sorted so the list is stable for logging.
	want := []string{"111", "1111111111", "222", "9876543210"}
	if len(batch.AccountKeys) != len(want) {
		t.Fatalf("account keys = %v, want %v", batch.AccountKeys, want)
	}
	for i := range want {
		if batch.AccountKeys[i] != want[i] {
			t.Fatalf("account keys = %v, want %v", batch.AccountKeys, want)
		}
	}
	if len(batch.Events) != 2 {
		t.Errorf("events = %d, want both accounts' messages", len(batch.Events))
	}
}

func TestDecodeRejectsForeignObject(t *testing.T) {
	// One subscription can carry several Meta products. A page-feed delivery is not
	// a WhatsApp message and must not be stored as one.
	a, _ := testAdapter(t)
	_, err := a.DecodeWebhook(context.Background(), []byte(`{"object":"page","entry":[]}`))
	if err == nil || !strings.Contains(err.Error(), "not a WhatsApp delivery") {
		t.Fatalf("error = %v", err)
	}
}

func TestDecodeIgnoresForeignMessagingProduct(t *testing.T) {
	body := wrapValue(`{"messaging_product":"messenger","messages":[{"id":"wamid.X","type":"text","text":{"body":"x"}}]}`)
	a, _ := testAdapter(t)
	batch, err := a.DecodeWebhook(context.Background(), body)
	if err != nil {
		t.Fatalf("DecodeWebhook: %v", err)
	}
	if len(batch.Events) != 0 || batch.Ignored != 1 {
		t.Errorf("events = %d ignored = %d", len(batch.Events), batch.Ignored)
	}
	if !strings.Contains(batch.Note, "messenger") {
		t.Errorf("note = %q", batch.Note)
	}
}

func TestDecodeRejectsOversizedBody(t *testing.T) {
	a, _ := testAdapterWithDeps(t, messaging.Deps{Limits: messaging.Limits{MaxWebhookBodyBytes: 48}})
	pad := `{"object":"whatsapp_business_account","entry":[],"padding":"` + strings.Repeat("p", 200) + `"}`
	if _, err := a.DecodeWebhook(context.Background(), []byte(pad)); err == nil {
		t.Fatal("an oversized webhook body was decoded")
	}
}

func TestDecodeMissingTimestampUsesTheWiredClock(t *testing.T) {
	fake := clock.NewFake(time.Date(2026, 4, 8, 10, 0, 0, 0, time.UTC))
	a, _ := testAdapterWithDeps(t, messaging.Deps{Clock: fake})
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": [{"from": "` + testWaID + `", "id": "wamid.T1", "type": "text", "text": {"body": "no time given"}}]
	}`)
	batch, err := a.DecodeWebhook(context.Background(), body)
	if err != nil {
		t.Fatalf("DecodeWebhook: %v", err)
	}
	msg := batch.Events[0].Message
	if !msg.Timestamp.Equal(fake.Now()) {
		t.Errorf("timestamp = %v, want the clock", msg.Timestamp)
	}
	// A message with no time is still a message; the note is what stops the inbox
	// from presenting a guessed time as the provider's.
	if !strings.Contains(msg.ParseNote, "no timestamp") {
		t.Errorf("parse note = %q", msg.ParseNote)
	}
}

func TestDecodeBadTimestampIsReported(t *testing.T) {
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": [{"from": "` + testWaID + `", "id": "wamid.T2", "timestamp": "not-a-unix-time", "type": "text", "text": {"body": "hi"}}]
	}`)
	msg := mustEvent(t, body).Message
	if !strings.Contains(msg.ParseNote, "not a unix time") {
		t.Errorf("parse note = %q", msg.ParseNote)
	}
}

func TestDecodeEmptyPayloadTypeNotesNoContent(t *testing.T) {
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": [{"from": "` + testWaID + `", "id": "wamid.E1", "type": "text", "text": {}}]
	}`)
	msg := mustEvent(t, body).Message
	if msg.ParseNote == "" || !strings.Contains(msg.ParseNote, "no text and no media") {
		t.Errorf("parse note = %q, want the empty-body case recorded", msg.ParseNote)
	}
}

func TestDecodeInboundErrorIsNoted(t *testing.T) {
	body := wrapValue(`{
		"messaging_product": "whatsapp",
		"metadata": {"phone_number_id": "` + testPhoneID + `"},
		"messages": [{"from": "` + testWaID + `", "id": "wamid.E2", "type": "text", "text": {"body": "hi"}, "errors": [{"code": 131057, "title": "Undeliverable message"}]}]
	}`)
	msg := mustEvent(t, body).Message
	if !strings.Contains(msg.ParseNote, "Undeliverable message") {
		t.Errorf("parse note = %q", msg.ParseNote)
	}
}

func TestFlexInt(t *testing.T) {
	cases := []struct {
		json string
		want int64
		err  bool
	}{
		{`1234`, 1234, false},
		{`"1234"`, 1234, false},
		{`null`, 0, false},
		{`""`, 0, false},
		{`-5`, 0, false},
		{`"abc"`, 0, true},
		{`12.5`, 0, true},
	}
	for _, c := range cases {
		var got struct {
			Size flexInt `json:"file_size"`
		}
		err := json.Unmarshal([]byte(`{"file_size":`+c.json+`}`), &got)
		if c.err {
			if err == nil {
				t.Errorf("flexInt accepted %s", c.json)
			}
			continue
		}
		if err != nil {
			t.Errorf("flexInt rejected %s: %v", c.json, err)
			continue
		}
		if got.Size.bytes() != c.want {
			t.Errorf("flexInt %s = %d, want %d", c.json, got.Size.bytes(), c.want)
		}
	}
}
