package imapsmtp

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"syscall"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

// redact is the single funnel every error string passes through. A provider
// error text can contain anything the remote server echoed back, and remote
// servers echo credentials, so nothing reaches an error or a log line without
// this.
func redact(s string) string { return secrets.Redact(s) }

// connectionProblem builds a classified, redacted connection error.
func connectionProblem(problem email.ConnectionProblem, detail string, err error) *email.ConnectionError {
	return &email.ConnectionError{
		Problem: problem,
		Detail:  redact(detail),
		Err:     err,
	}
}

// protocolKind is a server refusal, translated by the transport layer from the
// library's own error type. Keeping the translation at the boundary means the
// classification below never mentions emersion/go-imap, and a beta API change
// costs one file.
type protocolKind int

const (
	// kindAuth is "the server answered your credentials with NO".
	kindAuth protocolKind = iota
	// kindMailboxNotFound is a NO [NONEXISTENT] / "no such mailbox" answer.
	kindMailboxNotFound
	// kindProtocol is BAD: the server did not understand what we sent, or is
	// not really an IMAP/SMTP server.
	kindProtocol
	// kindUnavailable is a transient server-side NO: over quota, in use,
	// temporary failure.
	kindUnavailable
	// kindPlainAuthRejected means the server refused to authenticate without
	// encryption, which is a TLS configuration problem, not a wrong password.
	kindPlainAuthRejected
)

// protocolError carries a server refusal across the transport boundary.
type protocolError struct {
	Kind   protocolKind
	Server string // the server's own status text, already untrusted
	Err    error
}

// Error implements error.
func (e *protocolError) Error() string {
	return fmt.Sprintf("imapsmtp: server refused (%d): %s", int(e.Kind), redact(e.Server))
}

// Unwrap implements errors.Unwrap.
func (e *protocolError) Unwrap() error { return e.Err }

// classifyTransportError turns any dial/protocol failure into the actionable
// problem an operator needs. The order of checks is the logic: a specific
// server answer beats a generic network symptom, because "wrong password" and
// "server unreachable" look identical to a caller that only inspects an error
// string.
//
// An error that is already classified is returned unchanged. Classification runs
// at both the dial boundary and the session methods, and re-running it would
// demote a specific problem to the fallthrough answer: a rejected password would
// come back as "unreachable", which sends the operator to check the network
// instead of the credential.
//
// A context cancellation is passed through unchanged: the caller aborted, which
// is not a mailbox fault and must stay recognizable with
// errors.Is(err, context.Canceled).
func classifyTransportError(err error, mailbox string) error {
	if err == nil {
		return nil
	}

	var already *email.ConnectionError
	if errors.As(err, &already) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return connectionProblem(email.ProblemTimeout,
			fmt.Sprintf("the server accepted the connection but stopped answering while working on mailbox %q", mailbox), err)
	}

	var proto *protocolError
	if errors.As(err, &proto) {
		switch proto.Kind {
		case kindAuth:
			return connectionProblem(email.ProblemCredentials,
				"the server rejected these credentials. For Gmail this means an app password is required "+
					"(16 characters, created at Google Account > Security > App passwords); a normal password is "+
					"refused when 2-Step Verification is on. "+
					"Server said: "+proto.Server, proto.Err)
		case kindPlainAuthRejected:
			return connectionProblem(email.ProblemTLS,
				"the server refuses to authenticate over an unencrypted connection. Set the TLS mode to "+
					"implicit (port 993) or starttls (port 143) for IMAP, 465 or 587 for SMTP.", proto.Err)
		case kindMailboxNotFound:
			return connectionProblem(email.ProblemMailboxNotFound,
				fmt.Sprintf("mailbox %q does not exist on this server. Gmail's equivalent of All Mail is "+
					"\"[Gmail]/All Mail\" and it must be enabled in Gmail's IMAP settings.", mailbox), proto.Err)
		case kindProtocol:
			return connectionProblem(email.ProblemProtocol,
				"the server answered our protocol commands with an error, which usually means the port is not "+
					"an IMAP or SMTP port: "+proto.Server, proto.Err)
		case kindUnavailable:
			return connectionProblem(email.ProblemUnreachable,
				"the server is temporarily refusing work: "+proto.Server, proto.Err)
		}
	}

	var hostIdentityErr *x509.HostnameError
	if errors.As(err, &hostIdentityErr) {
		return connectionProblem(email.ProblemTLS,
			"the server's certificate is not valid for the configured host name. This is not a setting to "+
				"work around: fix the certificate or correct the host.", err)
	}
	var authErr x509.UnknownAuthorityError
	if errors.As(err, &authErr) {
		return connectionProblem(email.ProblemTLS,
			"the server's certificate chain could not be verified. A private CA needs its root in the system "+
				"trust store; an expired or self-signed certificate needs to be fixed on the server.", err)
	}
	var certErr *x509.CertificateInvalidError
	if errors.As(err, &certErr) {
		// Go already names the reason ("certificate has expired", "not authorized
		// to sign"), so it is passed through rather than re-derived from an
		// InvalidReason switch that would silently fall behind the next Go
		// release.
		return connectionProblem(email.ProblemTLS, "the server presented an invalid certificate: "+certErr.Error(), err)
	}
	if isTLSSymptom(err) {
		return connectionProblem(email.ProblemTLS,
			"the TLS handshake failed. The usual causes are a plain (non-TLS) port configured as TLS, a TLS "+
				"port configured as plain, or a server that needs SNI: "+err.Error(), err)
	}

	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return connectionProblem(email.ProblemUnreachable,
			fmt.Sprintf("the host name could not be resolved (%s): check imap_host/smtp_host", dnsErr.Name), err)
	}
	var sockErr *os.SyscallError
	if errors.As(err, &sockErr) && errors.Is(sockErr.Err, syscall.ECONNREFUSED) {
		return connectionProblem(email.ProblemUnreachable, "nothing is listening on that host and port", err)
	}
	if errors.Is(err, syscall.ECONNRESET) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return connectionProblem(email.ProblemUnreachable,
			"the server closed the connection mid-exchange; the mailbox was not modified", err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		// The cause names the step that ran out — a dial, a handshake, an idle
		// read — which is what separates "raise the timeout" from "that is the
		// wrong port". Dropping it would make timeoutError's careful message
		// unreachable for the person reading the log.
		return connectionProblem(email.ProblemTimeout,
			"the server did not answer within the configured deadline: "+errorDetail(err), err)
	}

	return connectionProblem(email.ProblemUnreachable, redact(err.Error()), err)
}

// isTLSSymptom recognizes a TLS failure that Go reports as a plain string
// rather than a typed error (handshake-vs-plaintext port is the classic case).
func isTLSSymptom(err error) bool {
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"tls:", "ssl", "record mac check", "bad record mac", "wrong version number",
		"certificate", "handshake failed", "unsupported protocol", "alert",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// classifyAuthNegotiation labels the case where the server's advertised
// mechanisms and the stored credential do not describe the same endpoint: an
// account pointed at a relay port, or an OAuth token against a server that only
// speaks passwords. The transport fallthrough would call that
// server_unreachable, and "check the network" is the wrong remedy for a
// settings mistake.
func classifyAuthNegotiation(err error) error {
	return connectionProblem(email.ProblemUnsupported, redact(err.Error()), err)
}

// errorDetail returns a redacted one-line description of an error for
// SendResult.Detail and last_error columns.
func errorDetail(err error) string {
	if err == nil {
		return ""
	}
	return redact(truncateOneLine(err.Error(), 512))
}

// truncateOneLine clips s to n bytes and removes line breaks, so a provider's
// multi-line error cannot smuggle a message body into a status column.
func truncateOneLine(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…[truncated]"
}
