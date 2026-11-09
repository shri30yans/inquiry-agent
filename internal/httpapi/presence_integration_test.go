//go:build integration

package httpapi

import (
	"net/http"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/presence"
)

func TestIntegrationPresenceRoutesAreTenantScoped(t *testing.T) {
	owner := newClient(t, newTestServer(t))
	session := createAccountSession(t, owner, uniqueEmail(t, "presence-owner"), "Presence owner")
	org := session.Workspaces[0].ID
	scoped := func(path string) string { return path + "?org=" + org }

	var members []presence.Member
	if status := owner.do(http.MethodGet, scoped("/api/presence"), nil, &members); status != http.StatusOK || len(members) != 1 || members[0].Available {
		t.Fatalf("initial presence status=%d members=%+v", status, members)
	}
	if status := owner.do(http.MethodPut, scoped("/api/presence/status"), map[string]string{"status": "available"}, nil); status != http.StatusNoContent {
		t.Fatalf("set status=%d", status)
	}
	if status := owner.do(http.MethodPost, scoped("/api/presence/heartbeat"), nil, nil); status != http.StatusNoContent {
		t.Fatalf("heartbeat=%d", status)
	}
	if status := owner.do(http.MethodGet, scoped("/api/presence"), nil, &members); status != http.StatusOK || len(members) != 1 || !members[0].Available {
		t.Fatalf("fresh presence status=%d members=%+v", status, members)
	}
	if status := owner.do(http.MethodPut, scoped("/api/presence/status"), map[string]string{"status": "busy"}, nil); status != http.StatusBadRequest {
		t.Fatalf("invalid status=%d", status)
	}
}
