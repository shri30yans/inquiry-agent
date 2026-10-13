package imapsmtp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"time"
)

// This file owns every TLS decision the adapter makes. It exists as its own
// file so the security posture can be audited in one screen.
//
// The posture, stated plainly:
//
//  1. Certificates are always verified against the system trust store, with
//     the dialled host as the expected ServerName. There is no plaintext
//     fallback: TLSModeStartTLS that finds an unadvertised STARTTLS is an
//     error, and TLSModeImplicit that fails its handshake is an error.
//  2. TLS 1.2 is the minimum version. Nothing here enables SSLv3-era
//     compatibility, and no export-grade or anonymous curve option is set.
//  3. InsecureSkipVerify does not appear in this package at all, not even
//     behind a flag. The only way to relax trust is to supply an alternative
//     root pool, which keeps verification and hostname checking intact.
//
// That relaxation is `emersionDialer.withRootCAs`. It is unexported, it takes
// an unexported receiver type, and nothing in AccountSettings, Limits, Deps or
// the registry reaches it: the production constructors (`New`, `NewWithDialer`
// callers in cmd/) always leave the pool nil. Its only callers are test files
// in this package, which use it to trust the ephemeral CA the in-process IMAP
// and SMTP servers generate. If you are tempted to wire it to configuration,
// the honest alternative is to put the CA certificate in the host trust store.

// tlsConfig builds the client configuration for one host.
//
// rootCAs may be nil, which means "use the system trust store" — the normal,
// production path. An empty serverName is rejected rather than defaulted,
// because a TLS client without a ServerName neither sends SNI (many hosted
// mailboxes serve several domains on one IP) nor verifies the hostname, and
// silently degrading to that would be the worst kind of convenience.
func tlsConfig(serverName string, rootCAs *x509.CertPool) (*tls.Config, error) {
	if serverName == "" {
		return nil, fmt.Errorf("imapsmtp: TLS requires an explicit server name")
	}
	return &tls.Config{
		ServerName: serverName,
		MinVersion: tls.VersionTLS12,
		RootCAs:    rootCAs,
	}, nil
}

// handshake upgrades an established TCP connection to TLS within timeout,
// aborting early if ctx is cancelled.
//
// The goroutine here is bounded by construction: exactly one per connection
// attempt, and it exits as soon as the handshake returns, because closing the
// conn unblocks tls.Conn.HandshakeContext. It exists because the deadline that
// crypto/tls honours and the cancellation a caller holds are different
// mechanisms; without both, a black-holed port would occupy a sync worker for
// the full kernel TCP timeout even after the request was abandoned.
func handshake(ctx context.Context, conn net.Conn, cfg *tls.Config, timeout time.Duration, addr string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		_ = conn.Close()
		return nil, err
	}

	hs := tls.Client(conn, cfg)
	if timeout > 0 {
		_ = conn.SetDeadline(time.Now().Add(timeout))
	}

	done := make(chan error, 1)
	go func() {
		done <- hs.HandshakeContext(ctx)
	}()

	select {
	case err := <-done:
		if err != nil {
			_ = conn.Close()
			return nil, err
		}
	case <-ctx.Done():
		_ = conn.Close()
		return nil, ctx.Err()
	case <-time.After(timeout):
		_ = conn.Close()
		return nil, &timeoutError{op: "handshake", addr: addr, timeout: timeout}
	}

	// Clear the handshake deadline: after this point reads belong to the IMAP
	// or SMTP client and must not inherit a short cap.
	_ = conn.SetDeadline(time.Time{})
	return hs, nil
}

// timeoutError reports a connection step that exceeded its configured deadline.
// It satisfies net.Error so classifyTransportError maps it to ProblemTimedOut
// rather than to a generic unreachable, which is the difference between "check
// your network" and "this mailbox server is slow, raise the timeout" for the
// person reading the log.
type timeoutError struct {
	op      string
	addr    string
	timeout time.Duration
}

func (e *timeoutError) Error() string {
	return fmt.Sprintf("imapsmtp: %s with %s exceeded %s", e.op, e.addr, e.timeout)
}

func (e *timeoutError) Timeout() bool { return true }

// Temporary keeps timeoutError assignable to net.Error, which still requires
// the deprecated method.
func (e *timeoutError) Temporary() bool { return true }
