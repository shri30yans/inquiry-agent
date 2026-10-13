package transactionalemail

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

type SNSWebhook struct {
	database *db.DB
	region   string
	topicARN string
	client   *http.Client
}

type snsEnvelope struct {
	Type              string          `json:"Type"`
	MessageID         string          `json:"MessageId"`
	TopicARN          string          `json:"TopicArn"`
	Message           string          `json:"Message"`
	Timestamp         string          `json:"Timestamp"`
	Subject           string          `json:"Subject"`
	Token             string          `json:"Token"`
	SubscribeURL      string          `json:"SubscribeURL"`
	UnsubscribeURL    string          `json:"UnsubscribeURL"`
	MessageAttributes json.RawMessage `json:"MessageAttributes"`
	SignatureVersion  string          `json:"SignatureVersion"`
	Signature         string          `json:"Signature"`
	SigningCertURL    string          `json:"SigningCertURL"`
}

func NewSNSWebhook(database *db.DB, region, topicARN string) (*SNSWebhook, error) {
	if database == nil || strings.TrimSpace(region) == "" || strings.TrimSpace(topicARN) == "" {
		return nil, fmt.Errorf("transactional email: SNS region, topic and database are required: %w", ErrInvalidEmail)
	}
	return &SNSWebhook{database: database, region: region, topicARN: topicARN, client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (h *SNSWebhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var envelope snsEnvelope
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		http.Error(w, "invalid SNS message", http.StatusBadRequest)
		return
	}
	if err := verifySNS(r.Context(), h.client, h.region, h.topicARN, envelope); err != nil {
		http.Error(w, "invalid SNS signature", http.StatusForbidden)
		return
	}
	switch envelope.Type {
	case "Notification":
		if err := h.recordNotification(r.Context(), envelope); err != nil {
			http.Error(w, "could not record notification", http.StatusInternalServerError)
			return
		}
	case "SubscriptionConfirmation":
		if err := confirmSNSSubscription(r.Context(), h.client, h.region, envelope.SubscribeURL); err != nil {
			http.Error(w, "could not confirm SNS subscription", http.StatusBadGateway)
			return
		}
	case "UnsubscribeConfirmation":
		// The subscription is already removed; returning 2xx avoids an endless
		// delivery retry while still leaving an operator-visible alert.
		slog.Error("SES bounce/complaint SNS subscription was removed", "topic_arn", h.topicARN)
	default:
		http.Error(w, "unsupported SNS message", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *SNSWebhook) recordNotification(ctx context.Context, e snsEnvelope) error {
	var ses struct {
		EventType        string `json:"eventType"`
		NotificationType string `json:"notificationType"`
		Bounce           struct {
			Type       string `json:"bounceType"`
			Recipients []struct {
				Email string `json:"emailAddress"`
			} `json:"bouncedRecipients"`
		} `json:"bounce"`
		Complaint struct {
			Recipients []struct {
				Email string `json:"emailAddress"`
			} `json:"complainedRecipients"`
		} `json:"complaint"`
	}
	if err := json.Unmarshal([]byte(e.Message), &ses); err != nil {
		return fmt.Errorf("transactional email: decode SES event: %w", err)
	}
	kind := strings.ToLower(ses.EventType)
	if kind == "" {
		kind = strings.ToLower(ses.NotificationType)
	}
	var recipients []string
	switch kind {
	case "bounce":
		if strings.EqualFold(ses.Bounce.Type, "permanent") {
			for _, r := range ses.Bounce.Recipients {
				recipients = append(recipients, r.Email)
			}
		}
	case "complaint":
		for _, r := range ses.Complaint.Recipients {
			recipients = append(recipients, r.Email)
		}
	default:
		return nil // Delivery and other non-suppression events need no state change.
	}
	if e.MessageID == "" {
		return errors.New("transactional email: SNS message id is missing")
	}
	seen := map[string]bool{}
	for _, raw := range recipients {
		address, err := mail.ParseAddress(strings.TrimSpace(raw))
		if err != nil {
			return fmt.Errorf("transactional email: invalid SES recipient: %w", err)
		}
		recipient := strings.ToLower(address.Address)
		if !validAddress(recipient) {
			return ErrInvalidEmail
		}
		seen[recipient] = true
	}
	return h.database.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		cmd, err := tx.Exec(ctx, `INSERT INTO transactional_email_events(sns_message_id,event_type) VALUES($1,$2) ON CONFLICT(sns_message_id) DO NOTHING`, e.MessageID, kind)
		if err != nil {
			return err
		}
		if cmd.RowsAffected() == 0 {
			return nil
		}
		for recipient := range seen {
			if _, err := tx.Exec(ctx, `INSERT INTO transactional_email_suppressions(recipient,reason,sns_message_id) VALUES($1,$2,$3) ON CONFLICT(recipient) DO NOTHING`, recipient, kind, e.MessageID); err != nil {
				return err
			}
		}
		return nil
	})
}

func verifySNS(ctx context.Context, client *http.Client, region, topic string, e snsEnvelope) error {
	if e.TopicARN != topic || e.MessageID == "" || e.Signature == "" || !validSNSCertURL(e.SigningCertURL, region) {
		return errors.New("SNS envelope identity is invalid")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, e.SigningCertURL, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("SNS signing certificate returned %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return errors.New("SNS signing certificate is not PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return errors.New("SNS signing certificate is not RSA")
	}
	canonical, err := snsCanonical(e)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(e.Signature)
	if err != nil {
		return err
	}
	var hash crypto.Hash
	switch e.SignatureVersion {
	case "1":
		hash = crypto.SHA1
	case "2":
		hash = crypto.SHA256
	default:
		return errors.New("unsupported SNS signature version")
	}
	var digest []byte
	if hash == crypto.SHA1 {
		sum := sha1.Sum(canonical)
		digest = sum[:]
	} else {
		sum := sha256.Sum256(canonical)
		digest = sum[:]
	}
	return rsa.VerifyPKCS1v15(pub, hash, digest, sig)
}

func snsCanonical(e snsEnvelope) ([]byte, error) {
	var fields []string
	switch e.Type {
	case "Notification":
		fields = []string{"Message", "MessageId"}
		if e.Subject != "" {
			fields = append(fields, "Subject")
		}
		fields = append(fields, "Timestamp", "TopicArn", "Type")
	case "SubscriptionConfirmation", "UnsubscribeConfirmation":
		fields = []string{"Message", "MessageId", "SubscribeURL", "Timestamp", "Token", "TopicArn", "Type"}
	default:
		return nil, errors.New("unsupported SNS message type")
	}
	values := map[string]string{"Message": e.Message, "MessageId": e.MessageID, "Subject": e.Subject, "Timestamp": e.Timestamp, "TopicArn": e.TopicARN, "Type": e.Type, "SubscribeURL": e.SubscribeURL, "Token": e.Token}
	var b strings.Builder
	for _, name := range fields {
		if values[name] == "" {
			return nil, fmt.Errorf("SNS %s is missing", name)
		}
		b.WriteString(name)
		b.WriteByte('\n')
		b.WriteString(values[name])
		b.WriteByte('\n')
	}
	return []byte(b.String()), nil
}

func validSNSCertURL(raw, region string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	want := "sns." + region + ".amazonaws.com"
	if u.Host != want && u.Host != want+".cn" {
		return false
	}
	return strings.HasPrefix(u.Path, "/SimpleNotificationService-") && strings.HasSuffix(u.Path, ".pem")
}

func confirmSNSSubscription(ctx context.Context, client *http.Client, region, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.RawQuery == "" {
		return errors.New("SNS subscription URL is invalid")
	}
	want := "sns." + region + ".amazonaws.com"
	if u.Host != want && u.Host != want+".cn" {
		return errors.New("SNS subscription URL host is invalid")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("SNS confirmation returned %s", resp.Status)
	}
	return nil
}
