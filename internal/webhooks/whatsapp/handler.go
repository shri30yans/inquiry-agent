// Package whatsapp exposes the provider webhook boundary. It authenticates
// exact request bytes before asking an adapter to decode them.
package whatsapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/messaging"
)

const maxWebhookBodyBytes = 8 << 20

// BatchProcessor accepts a provider batch after the handler verified and decoded it.
type BatchProcessor interface {
	ProcessWebhookBatch(context.Context, messaging.WebhookBatch) error
}

// Handler serves Meta's GET subscription challenge and POST event delivery.
// AppSecret and VerifyToken are injected by the composition root; they are
// never read from request-controlled values except for comparison.
type Handler struct {
	verifier    messaging.WebhookVerifier
	processor   BatchProcessor
	appSecret   string
	verifyToken string
}

func NewHandler(verifier messaging.WebhookVerifier, processor BatchProcessor, appSecret, verifyToken string) (*Handler, error) {
	if verifier == nil || processor == nil {
		return nil, errors.New("whatsapp webhook: verifier and processor are required")
	}
	if strings.TrimSpace(appSecret) == "" || strings.TrimSpace(verifyToken) == "" {
		return nil, errors.New("whatsapp webhook: app secret and verify token are required")
	}
	return &Handler{
		verifier: verifier, processor: processor,
		appSecret: appSecret, verifyToken: verifyToken,
	}, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.verifySubscription(w, r)
	case http.MethodPost:
		h.receive(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) verifySubscription(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	challenge, err := h.verifier.VerifyChallenge(
		query.Get("hub.mode"), query.Get("hub.challenge"),
		query.Get("hub.verify_token"), h.verifyToken,
	)
	if err != nil {
		http.Error(w, "webhook verification failed", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, challenge)
}

func (h *Handler) receive(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "webhook body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "could not read webhook body", http.StatusBadRequest)
		return
	}
	if err := h.verifier.VerifySignature(body, r.Header.Get("X-Hub-Signature-256"), h.appSecret); err != nil {
		http.Error(w, "invalid webhook signature", http.StatusUnauthorized)
		return
	}
	batch, err := h.verifier.DecodeWebhook(r.Context(), body)
	if err != nil {
		http.Error(w, "invalid webhook payload", http.StatusBadRequest)
		return
	}
	if err := h.processor.ProcessWebhookBatch(r.Context(), batch); err != nil {
		// Meta retries non-2xx deliveries. The ingestor deduplicates committed
		// events, so those retries do not create duplicate inbox messages.
		http.Error(w, "webhook processing failed; retry later", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "EVENT_RECEIVED")
}

var _ http.Handler = (*Handler)(nil)
