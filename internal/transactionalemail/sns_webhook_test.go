package transactionalemail

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVerifySNSSignatureAndEnvelopeBinding(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	certDER, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "SNS"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}, &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "SNS"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}, &private.PublicKey, private)
	if err != nil {
		t.Fatal(err)
	}
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	e := snsEnvelope{Type: "Notification", MessageID: "message-1", TopicARN: "arn:aws:sns:eu-west-1:123456789012:mail-events", Message: `{"eventType":"Bounce"}`, Timestamp: "2026-10-13T12:00:00Z", SignatureVersion: "2", SigningCertURL: "https://sns.eu-west-1.amazonaws.com/SimpleNotificationService-abc.pem"}
	canonical, err := snsCanonical(e)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(canonical)
	signature, err := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	e.Signature = base64.StdEncoding.EncodeToString(signature)
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(cert))), Header: make(http.Header), Request: r}, nil
	})}
	if err := verifySNS(context.Background(), client, "eu-west-1", e.TopicARN, e); err != nil {
		t.Fatalf("verifySNS: %v", err)
	}
	e.Message = "changed after signing"
	if err := verifySNS(context.Background(), client, "eu-west-1", e.TopicARN, e); err == nil {
		t.Fatal("modified SNS message passed signature verification")
	}
}

func TestValidSNSCertURLRejectsLookalikes(t *testing.T) {
	for _, raw := range []string{"http://sns.eu-west-1.amazonaws.com/SimpleNotificationService-x.pem", "https://sns.eu-west-1.amazonaws.com.attacker.invalid/SimpleNotificationService-x.pem", "https://sns.us-east-1.amazonaws.com/SimpleNotificationService-x.pem", "https://sns.eu-west-1.amazonaws.com/other.pem"} {
		if validSNSCertURL(raw, "eu-west-1") {
			t.Errorf("accepted unsafe SNS cert URL %q", raw)
		}
	}
}
