package outbound

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

const (
	webhookTimeout  = 5 * time.Second
	maxResponseSize = 64 << 10
)

// DeliverDue executes a bounded batch of requested or retryable deliveries.
func (r *Repository) DeliverDue(ctx context.Context, limit int) error {
	if limit < 1 || limit > 100 {
		return ErrInvalid
	}
	idsDue := []string{}
	err := r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		ids, err := r.claimDue(ctx, tx, dueDeliveriesQuery{Limit: limit})
		if err != nil {
			return fmt.Errorf("outbound: recover interrupted deliveries: %w", err)
		}
		idsDue = ids
		return nil
	})
	if err != nil {
		return err
	}
	var firstErr error
	for _, id := range idsDue {
		if err := r.deliver(ctx, id); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (r *Repository) deliver(ctx context.Context, id string) error {
	loaded, err := r.loadAttempt(ctx, id)
	if err != nil {
		return fmt.Errorf("outbound: load delivery: %w", err)
	}
	started := time.Now().UTC()
	var attempt int
	err = r.tx.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		var err error
		attempt, err = r.startAttempt(ctx, tx, deliveryStart{ID: id, At: started, MaxAttempts: MaxAttempts})
		return err
	})
	if err != nil {
		return fmt.Errorf("outbound: start delivery: %w", err)
	}
	secret, err := r.box.Open(loaded.SealedSecret)
	if err != nil {
		return r.fail(ctx, id, attempt, 0, err)
	}
	body := append([]byte(nil), loaded.Payload...)
	requestCtx, cancel := context.WithTimeout(ctx, webhookTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, loaded.Endpoint, bytes.NewReader(body))
	if err != nil {
		return r.fail(ctx, id, attempt, 0, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Inquiry-Event", loaded.EventType)
	req.Header.Set("Idempotency-Key", id)
	req.Header.Set("X-Inquiry-Signature", signatureHeader(secret, body))
	response, err := r.client.Do(req)
	if err != nil {
		return r.fail(ctx, id, attempt, 0, err)
	}
	defer response.Body.Close()
	read, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseSize+1))
	if readErr != nil {
		return r.fail(ctx, id, attempt, response.StatusCode, readErr)
	}
	if read > maxResponseSize {
		return r.fail(ctx, id, attempt, response.StatusCode, fmt.Errorf("webhook response exceeds %d bytes", maxResponseSize))
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return r.fail(ctx, id, attempt, response.StatusCode, fmt.Errorf("webhook returned HTTP %d", response.StatusCode))
	}
	err = r.confirmAttempt(ctx, deliveryResult{ID: id, Status: response.StatusCode})
	if err != nil {
		return fmt.Errorf("outbound: confirm delivery: %w", err)
	}
	return nil
}

func (r *Repository) fail(ctx context.Context, id string, attempt, status int, cause error) error {
	delay := time.Second * time.Duration(1<<(attempt-1))
	if delay > time.Minute {
		delay = time.Minute
	}
	err := r.failAttempt(ctx, deliveryFailure{ID: id, Status: status, Detail: cause.Error(), Delay: fmt.Sprintf("%f seconds", delay.Seconds())})
	if err != nil {
		return fmt.Errorf("outbound: record failed attempt: %w", err)
	}
	return fmt.Errorf("outbound: delivery attempt %d failed: %w", attempt, cause)
}

func webhookClient() *http.Client {
	transport := &http.Transport{TLSHandshakeTimeout: webhookTimeout, ResponseHeaderTimeout: webhookTimeout, DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, item := range ips {
				if blockedIP(item.IP) {
					return nil, ErrInvalid
				}
			}
			if len(ips) == 0 {
				return nil, ErrInvalid
			}
			return (&net.Dialer{Timeout: webhookTimeout}).DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	return &http.Client{Transport: transport, Timeout: webhookTimeout, CheckRedirect: checkWebhookRedirect}
}

func checkWebhookRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 3 {
		return http.ErrUseLastResponse
	}
	return validateURL(req.Context(), req.URL.String())
}

func signatureHeader(secret string, body []byte) string {
	sig := hmac.New(sha256.New, []byte(secret))
	_, _ = sig.Write(body)
	return "sha256=" + hex.EncodeToString(sig.Sum(nil))
}
