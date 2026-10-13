package whatsappcloud

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
)

// answer is one recorded provider reply for the scripted transport.
type answer struct {
	status int
	body   string
	// err makes the round trip fail the way a real transport does, which is the
	// only way to prove what the classification decides when no answer arrives.
	err error
}

func ok(body string) answer { return answer{status: http.StatusOK, body: body} }

func refused(status int, body string) answer { return answer{status: status, body: body} }

func failed(err error) answer { return answer{err: err} }

// scriptedTransport is the wire seam for tests. It records the requests the
// adapter built and replays prepared replies, so request shaping, response
// parsing and the delivery-state mapping are proven without a network.
type scriptedTransport struct {
	t       *testing.T
	answers []answer
	reqs    []*http.Request
	bodies  []string
}

func (s *scriptedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.t.Helper()
	s.reqs = append(s.reqs, req)
	body := ""
	if req.Body != nil {
		data, err := io.ReadAll(req.Body)
		if err != nil {
			s.t.Fatalf("read request body: %v", err)
		}
		body = string(data)
	}
	s.bodies = append(s.bodies, body)

	if len(s.answers) == 0 {
		// Exhausting the script is a test bug, not a provider outcome: failing here
		// stops the classification below from being proven against a reply the test
		// never intended to simulate.
		s.t.Fatalf("whatsappcloud test transport: no scripted answer left for %s %s", req.Method, req.URL)
	}
	a := s.answers[0]
	s.answers = s.answers[1:]
	if a.err != nil {
		return nil, a.err
	}
	return &http.Response{
		StatusCode: a.status,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(a.body)),
	}, nil
}

func (s *scriptedTransport) lastRequest() *http.Request {
	s.t.Helper()
	if len(s.reqs) == 0 {
		s.t.Fatal("the adapter made no request")
	}
	return s.reqs[len(s.reqs)-1]
}

func (s *scriptedTransport) lastBody() string {
	s.t.Helper()
	if len(s.bodies) == 0 {
		s.t.Fatal("the adapter sent no request body")
	}
	return s.bodies[len(s.bodies)-1]
}

const (
	testPhoneID = "123456789012345"
	testWABAID  = "9876543210"
	testToken   = "EAABlonglivedsystemusertoken"
	testNumber  = "+919876543210"
	testWaID    = "919876543210"
)

// testAccount is a connected account with valid settings and no secret material.
func testAccount() messaging.Account {
	return messaging.Account{
		ID:          "acct-wa-1",
		OrgID:       "org-1",
		Provider:    ProviderName,
		Address:     testNumber,
		DisplayName: "Acme Support",
		Settings:    []byte(`{"phone_number_id":"` + testPhoneID + `","waba_id":"` + testWABAID + `"}`),
	}
}

func testCredentials() messaging.Credentials {
	return messaging.Credentials{AccessToken: testToken, WebhookVerifyToken: "verify-token-1"}
}

// testAdapter wires the scripted transport and a frozen clock.
func testAdapter(t *testing.T, answers ...answer) (*Adapter, *scriptedTransport) {
	t.Helper()
	return testAdapterWithDeps(t, messaging.Deps{}, answers...)
}

func testAdapterWithDeps(t *testing.T, deps messaging.Deps, answers ...answer) (*Adapter, *scriptedTransport) {
	t.Helper()
	if deps.Clock == nil {
		deps.Clock = clock.NewFake(time.Date(2026, 4, 8, 10, 0, 0, 0, time.UTC))
	}
	rt := &scriptedTransport{t: t, answers: answers}
	return NewWithTransport(deps, rt), rt
}

// sendText is one plain-text outbound message to a customer.
func sendText(body string) messaging.OutboundMessage {
	return messaging.OutboundMessage{
		To:   messaging.Contact{ProviderID: testWaID},
		Text: body,
	}
}

func TestMain(m *testing.M) {
	// init() registers this adapter with the messaging registry. Asserting it here
	// fails the whole suite at the source instead of leaving every later test to
	// trip over the same missing wiring.
	if _, err := messaging.ForProvider(ProviderName); err != nil {
		panic("whatsappcloud: self-registration failed: " + err.Error())
	}
	os.Exit(m.Run())
}

func TestRegisteredAdapterIsThisOne(t *testing.T) {
	// The registry hands back what the matrix describes, so the two views of
	// capability must agree: a scheduler reads the matrix to decide not to poll,
	// and a worker reads the adapter to send.
	p, err := messaging.ForProviderWithDeps(ProviderName, messaging.Deps{})
	if err != nil {
		t.Fatalf("ForProviderWithDeps: %v", err)
	}
	a, ok := p.(*Adapter)
	if !ok {
		t.Fatalf("registry returned %T, want *whatsappcloud.Adapter", p)
	}
	if a.Channel() != messaging.ChannelWhatsApp || a.Provider() != ProviderName {
		t.Errorf("identity = %q/%q", a.Channel(), a.Provider())
	}
	matrix, _ := messaging.CapabilitiesFor(ProviderName)
	if a.Capabilities() != matrix {
		t.Errorf("adapter capabilities %+v differ from the matrix %+v", a.Capabilities(), matrix)
	}
}
