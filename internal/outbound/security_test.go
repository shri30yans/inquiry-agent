package outbound

import (
	"net"
	"net/http"
	"net/url"
	"testing"
)

func TestBlockedIP(t *testing.T) {
	tests := []struct {
		name string
		ip   string
	}{
		{name: "private", ip: "10.0.0.1"},
		{name: "loopback", ip: "127.0.0.1"},
		{name: "link local", ip: "169.254.1.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !blockedIP(net.ParseIP(tt.ip)) {
				t.Fatalf("blockedIP(%s) = false", tt.ip)
			}
		})
	}
}

func TestWebhookRedirectBlocksPrivateAddress(t *testing.T) {
	redirect, err := url.Parse("https://10.0.0.1/private")
	if err != nil {
		t.Fatal(err)
	}
	request := &http.Request{URL: redirect}
	if err := checkWebhookRedirect(request, []*http.Request{{}}); err == nil {
		t.Fatal("redirect to loopback was allowed")
	}
}

func TestSignatureHeader(t *testing.T) {
	got := signatureHeader("secret", []byte(`{"id":"1"}`))
	want := "sha256=6146142a2ce0159e84c0767881e4ec80bc397da62526e7d19f70795eb79460c0"
	if got != want {
		t.Fatalf("signature header = %q, want %q", got, want)
	}
}
