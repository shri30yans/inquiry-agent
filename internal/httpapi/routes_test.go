package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
)

func TestTenantAPIRejectsMissingPermission(t *testing.T) {
	called := false
	handler := (&Server{}).tenantAPI("", func(_ http.ResponseWriter, _ *http.Request, _ string) {
		called = true
	})
	p := identity.NewPrincipal("user-1", "Agent", []identity.Membership{{
		OrgID: "org-1", UserID: "user-1", Role: identity.RoleAgent, Status: identity.MembershipActive,
	}})
	r := httptest.NewRequest("POST", "/api/test?org=org-1", nil)
	r = r.WithContext(context.WithValue(r.Context(), principalKey, p))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, r)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	if called {
		t.Fatal("permissionless route handler was called")
	}
}
