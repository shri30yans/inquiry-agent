package imapsmtp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
)

// The synchronization tests run the real cursor arithmetic, batching and
// sink-handling logic against a scripted imapSession. The protocol layer itself
// (emersion.go) is not exercised here; it needs a live server.

func syncAccount() email.Account {
	return email.Account{
		ID:          "acct-1",
		OrgID:       "org-1",
		Provider:    ProviderName,
		Address:     "ops@example.test",
		DisplayName: "Example Ops",
		Settings: rawSettings(AccountSettings{
			IMAPHost: "imap.example.test",
			IMAPTLS:  TLSModeImplicit,
			SMTPHost: "smtp.example.test",
		}),
	}
}

func syncCredentials() email.Credentials {
	return email.Credentials{Values: map[string]string{"imap_login": "app-password", "smtp_login": "app-password"}}
}

// scriptedSession is an imapSession that answers from fixed data and records
// what the adapter asked for.
type scriptedSession struct {
	state     mailboxState
	selectErr error
	listErr   error
	// lists and selects count the probes TestConnection is supposed to make; a
	// connection test that only checked the returned error could not tell a
	// skipped LIST from a successful one.
	lists   int
	selects int

	searchFrom []uint32
	uids       []uint32
	searchErr  error

	// fetch responds per call; a short slice means "return nothing".
	fetch    []fetchBatch
	calls    int
	closed   int
	stats    unilateralStats
	maxBytes []int64
}

type fetchBatch struct {
	msgs []fetchedMessage
	err  error
}

func (s *scriptedSession) selectMailbox(mailbox string) (mailboxState, error) {
	s.selects++
	if s.selectErr != nil {
		return mailboxState{}, s.selectErr
	}
	state := s.state
	if state.Name == "" {
		state.Name = mailbox
	}
	return state, nil
}

func (s *scriptedSession) listMailboxes() ([]string, error) {
	s.lists++
	if s.listErr != nil {
		return nil, s.listErr
	}
	return []string{s.state.Name}, nil
}

func (s *scriptedSession) searchUIDs(from uint32) ([]uint32, error) {
	s.searchFrom = append(s.searchFrom, from)
	if s.searchErr != nil {
		return nil, s.searchErr
	}
	return s.uids, nil
}

func (s *scriptedSession) fetchMessages(uids []uint32, maxBytes int64) ([]fetchedMessage, error) {
	s.calls++
	s.maxBytes = append(s.maxBytes, maxBytes)
	b := fetchBatch{}
	if s.calls <= len(s.fetch) {
		b = s.fetch[s.calls-1]
	}
	if len(b.msgs) == 0 && b.err == nil {
		// A script that runs out of batches answers with the messages it was
		// asked for, so tests only describe the interesting cases.
		for _, uid := range uids {
			b.msgs = append(b.msgs, messageAt(uid))
		}
	}
	return b.msgs, b.err
}

func (s *scriptedSession) unilateralCounts() unilateralStats { return s.stats }

func (s *scriptedSession) close() error {
	s.closed++
	return nil
}

// messageAt builds one fetched message with a parseable body.
func messageAt(uid uint32) fetchedMessage {
	return fetchedMessage{
		UID:  uid,
		Size: 200,
		Body: []byte(fmt.Sprintf(
			"Message-ID: <uid-%d@sender.example.test>\r\nFrom: Customer <cust@example.test>\r\n"+
				"To: ops@example.test\r\nSubject: Re: invoice %d\r\nDate: Mon, 05 Jan 2026 10:00:00 +0000\r\n\r\nbody %d\r\n",
			uid, uid, uid)),
		InternalDate: time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC),
	}
}

type scriptedDialer struct {
	session   *scriptedSession
	conn      *scriptedConn
	dialErr   error
	smtpErr   error
	acctSeen  []string
	limitsRun []email.Limits
}

func (d *scriptedDialer) dialIMAP(_ context.Context, acct email.Account, _ AccountSettings, _ email.Credentials, limits email.Limits) (imapSession, error) {
	d.acctSeen = append(d.acctSeen, acct.ID)
	d.limitsRun = append(d.limitsRun, limits)
	if d.dialErr != nil {
		return nil, d.dialErr
	}
	return d.session, nil
}

func (d *scriptedDialer) dialSMTP(_ context.Context, acct email.Account, _ AccountSettings, _ email.Credentials, _ email.Limits) (smtpConn, error) {
	d.acctSeen = append(d.acctSeen, acct.ID)
	if d.smtpErr != nil {
		return nil, d.smtpErr
	}
	return d.conn, nil
}

func testAdapter(t *testing.T, d *scriptedDialer, deps email.Deps) *Adapter {
	t.Helper()
	if d.conn == nil {
		d.conn = &scriptedConn{exts: map[string]string{"AUTH": "PLAIN LOGIN"}}
	}
	if deps.Clock == nil {
		deps.Clock = clock.NewFake(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
	}
	return NewWithDialer(deps, d)
}

func TestFirstSyncStoresEveryMessage(t *testing.T) {
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 42, UIDNext: 6},
		uids:  []uint32{1, 2, 3},
	}
	var got []email.InboundMessage
	sink := func(_ context.Context, m email.InboundMessage) error {
		got = append(got, m)
		return nil
	}

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	res, err := a.InitialSync(context.Background(), syncAccount(), syncCredentials(), 0, sink)
	if err != nil {
		t.Fatalf("InitialSync: %v", err)
	}
	if len(got) != 3 || res.Created != 3 || res.Fetched != 3 {
		t.Fatalf("stored %d messages, result %+v", len(got), res)
	}
	if sess.searchFrom[0] != 1 {
		t.Errorf("first sync searched from UID %d, want 1", sess.searchFrom[0])
	}
	if parseTestCursor(t, res.NewCursor).UIDValidity != 42 || parseTestCursor(t, res.NewCursor).LastUID != 3 {
		t.Errorf("cursor = %+v, want {42 3}", res.NewCursor)
	}
	if res.Rebuilt != 0 || res.CursorReset {
		t.Errorf("a first sync is not a rebuild: %+v", res)
	}
	if got[0].ProviderMessageID != "imap:INBOX:42:1" {
		t.Errorf("provider id = %q", got[0].ProviderMessageID)
	}
	if got[0].InternetMessageID != "uid-1@sender.example.test" {
		t.Errorf("internet id = %q", got[0].InternetMessageID)
	}
	if sess.closed != 1 {
		t.Errorf("session closed %d times", sess.closed)
	}
}

func TestUnparseableBodyFallsBackToTheServersEnvelope(t *testing.T) {
	// A message the MIME parser cannot read at all still has to reach the inbox.
	// The server's ENVELOPE carries the subject, the sender and the identifiers
	// that make the message threadable, so the customer's mail is visible and
	// explainable rather than lost.
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 42},
		uids:  []uint32{7},
		fetch: []fetchBatch{{msgs: []fetchedMessage{{
			UID:  7,
			Size: 512,
			Envelope: &envelopeData{
				Subject:   "Invoice 42 is overdue",
				From:      []email.Mailbox{{DisplayName: "Customer", Address: "cust@example.test"}},
				To:        []email.Mailbox{{Address: "ops@example.test"}},
				MessageID: "<uid-7@sender.example.test>",
				InReplyTo: []string{"<ancient-6@sender.example.test>"},
				Date:      time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC),
			},
		}}}},
	}
	var got []email.InboundMessage
	sink := func(_ context.Context, m email.InboundMessage) error {
		got = append(got, m)
		return nil
	}

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	res, err := a.InitialSync(context.Background(), syncAccount(), syncCredentials(), 0, sink)
	if err != nil {
		t.Fatalf("InitialSync: %v", err)
	}
	if res.Created != 1 || len(got) != 1 {
		t.Fatalf("created %d of 1 unreadable message, sink got %d", res.Created, len(got))
	}
	msg := got[0]
	if msg.Subject != "Invoice 42 is overdue" || msg.From.Address != "cust@example.test" {
		t.Errorf("envelope fields = %q from %+v", msg.Subject, msg.From)
	}
	if msg.InternetMessageID != "uid-7@sender.example.test" {
		t.Errorf("InternetMessageID = %q, want the envelope's without angle brackets", msg.InternetMessageID)
	}
	if msg.InReplyTo != "ancient-6@sender.example.test" {
		t.Errorf("InReplyTo = %q, want it threaded from the envelope", msg.InReplyTo)
	}
	if msg.ProviderMessageID != "imap:INBOX:42:7" {
		t.Errorf("provider id = %q, want the UID-derived key", msg.ProviderMessageID)
	}
	if msg.Date.IsZero() {
		t.Errorf("Date is zero, want the envelope's arrival time so the stub sorts in the thread")
	}
	if !strings.Contains(msg.ParseNote, "envelope") {
		t.Errorf("ParseNote = %q, want it to say the envelope was all there was", msg.ParseNote)
	}
}

func TestIncrementalStartsAboveTheCursor(t *testing.T) {
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 42},
		uids:  []uint32{11, 12},
	}
	count := 0
	sink := func(_ context.Context, _ email.InboundMessage) error { count++; return nil }

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	res, err := a.SyncSince(context.Background(), syncAccount(), syncCredentials(),
		acceptedCursor(42, 10), 0, sink)
	if err != nil {
		t.Fatalf("SyncSince: %v", err)
	}
	if sess.searchFrom[0] != 11 {
		t.Errorf("search started at %d, want 11", sess.searchFrom[0])
	}
	if count != 2 || parseTestCursor(t, res.NewCursor).LastUID != 12 {
		t.Errorf("count %d cursor %+v", count, res.NewCursor)
	}
}

func TestUIDValidityChangeRebuildsTheFolder(t *testing.T) {
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 99},
		uids:  []uint32{1, 2},
	}
	var seen []string
	sink := func(_ context.Context, m email.InboundMessage) error {
		seen = append(seen, m.ProviderMessageID)
		return nil
	}

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	res, err := a.SyncSince(context.Background(), syncAccount(), syncCredentials(),
		acceptedCursor(42, 500), 0, sink)
	if err != nil {
		t.Fatalf("SyncSince: %v", err)
	}
	if !res.CursorReset || res.Rebuilt != 2 {
		t.Errorf("expected a rebuild of 2, got %+v", res)
	}
	if sess.searchFrom[0] != 1 {
		t.Errorf("a rebuild must search from 1, got %d", sess.searchFrom[0])
	}
	if parseTestCursor(t, res.NewCursor).UIDValidity != 99 || parseTestCursor(t, res.NewCursor).LastUID != 2 {
		t.Errorf("cursor must move into the new namespace: %+v", res.NewCursor)
	}
	if len(seen) != 2 || seen[0] != "imap:INBOX:99:1" {
		t.Errorf("sink saw %v", seen)
	}
}

// A sink error is the platform's transaction failing. The cursor must stay on
// the last message the sink accepted, or the next run skips mail.
func TestSinkFailureHoldsTheCursorBack(t *testing.T) {
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 7},
		uids:  []uint32{4, 5, 6},
	}
	boom := errors.New("insert: unique index")
	n := 0
	sink := func(_ context.Context, _ email.InboundMessage) error {
		n++
		if n == 2 {
			return boom
		}
		return nil
	}

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{Limits: email.Limits{MaxSyncBatch: 10}})
	res, err := a.SyncSince(context.Background(), syncAccount(), syncCredentials(),
		acceptedCursor(7, 3), 0, sink)
	if !errors.Is(err, boom) {
		t.Fatalf("sink error lost: %v", err)
	}
	if res.Created != 1 || res.Fetched != 2 {
		t.Errorf("result = %+v", res)
	}
	if parseTestCursor(t, res.NewCursor).LastUID != 4 {
		t.Errorf("cursor advanced to %d past a message the sink rejected", parseTestCursor(t, res.NewCursor).LastUID)
	}
	if sess.closed != 1 {
		t.Errorf("session left open")
	}
}

func TestDuplicateStillAdvancesTheCursor(t *testing.T) {
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 7},
		uids:  []uint32{8, 9},
	}
	sink := func(_ context.Context, _ email.InboundMessage) error { return email.ErrDuplicate }

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	res, err := a.SyncSince(context.Background(), syncAccount(), syncCredentials(),
		acceptedCursor(7, 7), 0, sink)
	if err != nil {
		t.Fatalf("a duplicate must not fail the run: %v", err)
	}
	if res.Duplicates != 2 || res.Created != 0 {
		t.Errorf("result = %+v", res)
	}
	if parseTestCursor(t, res.NewCursor).LastUID != 9 {
		t.Errorf("cursor stuck at %d; the next run would re-read the whole folder", parseTestCursor(t, res.NewCursor).LastUID)
	}
}

// The batch that did not deliver everything it asked for is re-read next time,
// even though some of its messages were already stored.
func TestPartialFetchRewindsToBeforeTheBatch(t *testing.T) {
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 7},
		uids:  []uint32{20, 21},
		fetch: []fetchBatch{{
			msgs: []fetchedMessage{messageAt(20)},
			err:  errors.New("connection lost mid-literal"),
		}},
	}
	var ids []string
	sink := func(_ context.Context, m email.InboundMessage) error {
		ids = append(ids, m.ProviderMessageID)
		return nil
	}

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	res, err := a.SyncSince(context.Background(), syncAccount(), syncCredentials(),
		acceptedCursor(7, 19), 0, sink)
	if err == nil {
		t.Fatal("a truncated fetch must report failure")
	}
	if len(ids) != 1 {
		t.Fatalf("sink got %d messages", len(ids))
	}
	if parseTestCursor(t, res.NewCursor).LastUID != 19 {
		t.Errorf("cursor = %d, want 19 so UID 21 is re-read rather than skipped", parseTestCursor(t, res.NewCursor).LastUID)
	}
	if res.Fetched != 1 {
		t.Errorf("Fetched = %d", res.Fetched)
	}
}

func TestLimitCapsHowMuchOneRunTouches(t *testing.T) {
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 7},
		uids:  []uint32{1, 2, 3, 4, 5},
	}
	count := 0
	sink := func(_ context.Context, _ email.InboundMessage) error { count++; return nil }

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	res, err := a.InitialSync(context.Background(), syncAccount(), syncCredentials(), 2, sink)
	if err != nil {
		t.Fatalf("InitialSync: %v", err)
	}
	if count != 2 || parseTestCursor(t, res.NewCursor).LastUID != 2 {
		t.Errorf("limit ignored: %d stored, cursor %+v", count, res.NewCursor)
	}
}

func TestUIDsBelowTheCursorAreDiscarded(t *testing.T) {
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 7},
		// A server that ignores the range and answers the whole folder.
		uids: []uint32{2, 9, 3},
	}
	var got []string
	sink := func(_ context.Context, m email.InboundMessage) error {
		got = append(got, m.ProviderMessageID)
		return nil
	}

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	res, err := a.SyncSince(context.Background(), syncAccount(), syncCredentials(),
		acceptedCursor(7, 8), 0, sink)
	if err != nil {
		t.Fatalf("SyncSince: %v", err)
	}
	if len(got) != 1 || got[0] != "imap:INBOX:7:9" {
		t.Errorf("old mail re-delivered: %v", got)
	}
	if parseTestCursor(t, res.NewCursor).LastUID != 9 {
		t.Errorf("cursor moved backwards to %d", parseTestCursor(t, res.NewCursor).LastUID)
	}
}

func TestExhaustedCursorAsksTheServerForNothing(t *testing.T) {
	sess := &scriptedSession{state: mailboxState{Name: "INBOX", UIDValidity: 7}}
	called := false
	sink := func(_ context.Context, _ email.InboundMessage) error { called = true; return nil }

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	res, err := a.SyncSince(context.Background(), syncAccount(), syncCredentials(),
		acceptedCursor(7, 4294967295), 0, sink)
	if err != nil {
		t.Fatalf("SyncSince: %v", err)
	}
	if called || sess.calls != 0 || len(sess.searchFrom) != 0 {
		t.Errorf("a saturated cursor still queried the server: calls=%d search=%v", sess.calls, sess.searchFrom)
	}
	if parseTestCursor(t, res.NewCursor).LastUID != 4294967295 {
		t.Errorf("cursor rewritten: %+v", res.NewCursor)
	}
}

func TestFetchBatchSizeComesFromLimits(t *testing.T) {
	sess := &scriptedSession{
		state: mailboxState{Name: "INBOX", UIDValidity: 7},
		uids:  []uint32{1, 2, 3, 4},
	}
	sink := func(_ context.Context, _ email.InboundMessage) error { return nil }

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{Limits: email.Limits{MaxSyncBatch: 3, MaxMessageBytes: 4096}})
	if _, err := a.InitialSync(context.Background(), syncAccount(), syncCredentials(), 0, sink); err != nil {
		t.Fatalf("InitialSync: %v", err)
	}
	if sess.calls != 2 {
		t.Errorf("4 uids with a batch of 3 produced %d fetches", sess.calls)
	}
	for _, got := range sess.maxBytes {
		if got != 4096 {
			t.Errorf("fetch allowed %d bytes, want the configured 4096", got)
		}
	}
}

func TestMailboxNotFoundIsReportedAsAProblem(t *testing.T) {
	sess := &scriptedSession{selectErr: &protocolError{Kind: kindMailboxNotFound, Server: "NONEXISTENT: no such mailbox", Err: errors.New("select")}}
	sink := func(_ context.Context, _ email.InboundMessage) error { return nil }

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	_, err := a.InitialSync(context.Background(), syncAccount(), syncCredentials(), 0, sink)
	var ce *email.ConnectionError
	if !errors.As(err, &ce) {
		t.Fatalf("want *email.ConnectionError, got %T: %v", err, err)
	}
	if ce.Problem != email.ProblemMailboxNotFound {
		t.Errorf("problem = %q, want mailbox_not_found (%s)", ce.Problem, ce.Detail)
	}
}

func TestSyncRejectsNilSink(t *testing.T) {
	sess := &scriptedSession{state: mailboxState{Name: "INBOX", UIDValidity: 7}}
	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	// A nil sink would fetch mail and throw it away while advancing the stored
	// cursor, which is indistinguishable from losing it.
	_, err := a.InitialSync(context.Background(), syncAccount(), syncCredentials(), 0, nil)
	if err == nil || !strings.Contains(err.Error(), "MessageSink") {
		t.Fatalf("error = %v", err)
	}
	if sess.calls != 0 {
		t.Errorf("the adapter fetched %d batches with no sink to give them to", sess.calls)
	}
}

func TestSyncRejectsMissingInputs(t *testing.T) {
	sess := &scriptedSession{state: mailboxState{Name: "INBOX", UIDValidity: 7}}
	base := syncAccount()

	cases := []struct {
		name    string
		mutate  func(*email.Account, *email.Credentials)
		wantErr string
	}{
		{"no credential", func(_ *email.Account, c *email.Credentials) { *c = email.Credentials{} }, "imap_login"},
		{"no host", func(a *email.Account, _ *email.Credentials) {
			mutateAccountSettings(a, func(s *AccountSettings) { s.IMAPHost = "" })
		}, "imap_host"},
		{"provider cursor", func(*email.Account, *email.Credentials) {}, "invalid stored cursor"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			acct, creds := base, syncCredentials()
			c.mutate(&acct, &creds)
			a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
			sink := func(_ context.Context, _ email.InboundMessage) error { return nil }

			var err error
			if c.name == "provider cursor" {
				_, err = a.SyncSince(context.Background(), acct, creds,
					email.SyncCursor{Value: "History-ID-From-Gmail"}, 0, sink)
			} else {
				_, err = a.InitialSync(context.Background(), acct, creds, 0, sink)
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error = %v, want it to mention %q", err, c.wantErr)
			}
			if strings.Contains(err.Error(), "History-ID-From-Gmail") {
				t.Errorf("the error echoed the provider cursor token: %v", err)
			}
		})
	}
}

func TestDialFailureEndsTheRun(t *testing.T) {
	d := &scriptedDialer{dialErr: connectionProblem(email.ProblemUnreachable, "imap.example.test:993 refused", errors.New("connection refused"))}
	sink := func(_ context.Context, _ email.InboundMessage) error {
		t.Fatal("sink called after a failed dial")
		return nil
	}

	a := testAdapter(t, d, email.Deps{})
	_, err := a.InitialSync(context.Background(), syncAccount(), syncCredentials(), 0, sink)
	var ce *email.ConnectionError
	if !errors.As(err, &ce) || ce.Problem != email.ProblemUnreachable {
		t.Fatalf("want unreachable, got %v", err)
	}
}

func TestSessionClosesEvenWhenTheSearchFails(t *testing.T) {
	sess := &scriptedSession{
		state:     mailboxState{Name: "INBOX", UIDValidity: 7},
		searchErr: errors.New("UID SEARCH failed"),
	}
	sink := func(_ context.Context, _ email.InboundMessage) error { return nil }

	a := testAdapter(t, &scriptedDialer{session: sess}, email.Deps{})
	if _, err := a.InitialSync(context.Background(), syncAccount(), syncCredentials(), 0, sink); err == nil {
		t.Fatal("search failure swallowed")
	}
	if sess.closed != 1 {
		t.Errorf("session left open after a search failure")
	}
}

func parseTestCursor(t *testing.T, cursor email.SyncCursor) imapCursor {
	t.Helper()
	var position imapCursor
	if err := json.Unmarshal([]byte(cursor.Value), &position); err != nil {
		t.Fatalf("decode opaque cursor: %v", err)
	}
	return position
}
