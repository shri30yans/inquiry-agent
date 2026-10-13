package imapsmtp

import (
	"context"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

// This file declares the entire protocol surface the synchronization and
// sending logic depends on. It deliberately uses no type from
// emersion/go-imap/v2 or go-smtp: when a beta release changes the library API,
// only emersion.go has to change, and the cursor arithmetic, parsing and
// send-state mapping in this package keep being exercised by their own tests.

// mailboxState is what SELECT reports about a folder.
type mailboxState struct {
	// Name is the folder as the server normalized it.
	Name string
	// NumMessages is the EXISTS count at the moment of SELECT.
	NumMessages uint32
	// UIDNext is the UID the next appended message will get.
	UIDNext uint32
	// UIDValidity identifies the UID namespace of this folder. It changes when
	// the server recreates the folder, which invalidates every stored UID.
	UIDValidity uint32
	// Flags lists the flag names the folder uses.
	Flags []string
	// Capabilities are the server capabilities in effect after authentication.
	Capabilities []string
}

// fetchedMessage is one message read out of a folder.
type fetchedMessage struct {
	UID   uint32
	Flags []string
	// Size is the RFC822.SIZE reported by the server, which may exceed len(Body)
	// when the fetch was capped.
	Size int64
	// InternalDate is the server's arrival time, used when the Date header is
	// missing or unparseable.
	InternalDate time.Time
	// Body is the raw RFC 5322 message, possibly a prefix of the real thing.
	Body []byte
	// Truncated is true when the server had more bytes than Body holds.
	Truncated bool
	// Envelope is the server-parsed envelope. It is the fallback when the body
	// cannot be parsed at all: subject, sender and Message-ID survive from it,
	// so a malformed message still becomes a usable row.
	Envelope *envelopeData
}

// envelopeData holds the subset of an IMAP ENVELOPE this platform uses.
type envelopeData struct {
	Subject   string
	From      []email.Mailbox
	To        []email.Mailbox
	Cc        []email.Mailbox
	Date      time.Time
	MessageID string
	// InReplyTo carries the whole list the server reported; RFC 2060 allowed
	// multiple identifiers there even though modern clients send one.
	InReplyTo  []string
	References []string
}

// imapSession is the only thing sync.go needs from an IMAP server.
//
// Every method must be safe to call exactly once per session, must respect the
// context the session was dialled with, and must leave the session closed or
// closable on error. close() is idempotent.
type imapSession interface {
	// selectMailbox enters a folder. A folder that does not exist returns an
	// error that classifyTransportError recognizes as email.ProblemMailboxNotFound.
	selectMailbox(mailbox string) (mailboxState, error)

	// listMailboxes returns folder names, used by TestConnection to prove the
	// session can do more than authenticate.
	listMailboxes() ([]string, error)

	// searchUIDs returns the UIDs of all messages with UID >= from, ascending
	// and de-duplicated. from == 1 means the whole folder.
	searchUIDs(from uint32) ([]uint32, error)

	// fetchMessages reads whole messages, capped at maxBytes each.
	//
	// It returns the messages that were fully received before any failure. A
	// message whose literal was cut short by a disconnect is NOT returned:
	// half a body must never be stored as if it were the whole email.
	fetchMessages(uids []uint32, maxBytes int64) ([]fetchedMessage, error)

	// unilateralCounts reports how many unsolicited EXISTS/EXPUNGE/FETCH
	// responses arrived, for logging. Message content is never included.
	unilateralCounts() unilateralStats

	// close terminates the session. Idempotent.
	close() error
}

// unilateralStats counts server-initiated responses seen during a run. They are
// recorded because a mailbox that changes underneath a sync is the reason the
// sync is UID-based: sequence numbers move, UIDs do not.
type unilateralStats struct {
	Exists  uint32
	Expunge uint32
	Fetch   uint32
	Mailbox uint32
}

// submitStage says how far an SMTP exchange got. It is the input to the honest
// delivery decision: the same byte sequence means completely different things
// depending on whether the server had granted DATA.
type submitStage int

const (
	// stageNotConnected means the TCP/TLS/EHLO path never completed.
	stageNotConnected submitStage = iota
	// stageMailRejected means MAIL FROM was refused.
	stageMailRejected
	// stageRcptRejected means RCPT TO was refused.
	stageRcptRejected
	// stageDataGranted means the server answered 354 and the body transfer
	// began.
	stageDataGranted
	// stageBodyTransferred means the body and the terminating dot were written.
	stageBodyTransferred
	// stageReplyReceived means the server sent its final reply after the dot.
	stageReplyReceived
)

// submissionRequest is one SMTP transaction.
type submissionRequest struct {
	// From is the envelope sender (MAIL FROM), the raw address without angle
	// brackets or display name.
	From string
	// To is the envelope recipient list: To + Cc + Bcc. Bcc never appears in
	// the message headers.
	To []string
	// Size is the serialized message length, advertised in MAIL FROM SIZE= when
	// the server supports it.
	Size int64
	// Body is the complete RFC 5322 message including headers.
	Body []byte
}

// submissionOutcome is what actually happened during a submission, without any
// interpretation. classifySubmission turns it into an email.SendState.
type submissionOutcome struct {
	Stage submitStage
	// Code is the SMTP reply code the server sent, 0 when no reply was read.
	Code int
	// Detail is the SMTP status text or transport error, already redacted.
	Detail string
	// Err is the transport error, if any.
	Err error
}

// smtpConn is the only thing send.go needs from an SMTP server.
//
// Authentication is deliberately not part of this interface: dialSMTP completes
// the SASL exchange before returning a connection, so no caller can hand a
// recipient to a relay it has not yet proven itself to.
type smtpConn interface {
	// extension returns the EHLO parameter value for a keyword
	// ("8BITMIME", "SIZE", "AUTH", ...), and whether the server offered it.
	extension(key string) (string, bool)

	// submit performs MAIL FROM, RCPT TO and DATA. It never retries.
	submit(req submissionRequest) submissionOutcome

	// close terminates the session. Idempotent.
	close() error
}

// dialer turns settings and credentials into a live session. The seam exists so
// the sync and send algorithms can be tested against an in-process server
// without duplicating the dial logic in every test.
// The account is passed as well as its settings because the login name falls
// back to the mailbox address when neither credentials nor settings name a user
// (see imapUser); that precedence is resolved here rather than duplicated in
// the sync and send paths.
type dialer interface {
	dialIMAP(ctx context.Context, acct email.Account, settings AccountSettings, creds email.Credentials, limits email.Limits) (imapSession, error)
	dialSMTP(ctx context.Context, acct email.Account, settings AccountSettings, creds email.Credentials, limits email.Limits) (smtpConn, error)
}
