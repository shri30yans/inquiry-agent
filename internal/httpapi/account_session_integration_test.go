//go:build integration

package httpapi

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationAccountSessionConcurrentTabsAndLegacyReplay(t *testing.T) {
	base := newTestServer(t)
	client := newClient(t, base)
	client.signInAs(unique(t, "account-tabs")+"@example.com", "Account Person")
	// Read-only session projection cannot create an account as a side effect.
	var before sessionResponse
	if status := client.do("GET", "/api/me", nil, &before); status != http.StatusOK || before.Account != nil {
		t.Fatalf("unprovisioned /me: status=%d account=%+v", status, before.Account)
	}

	const tabs = 8
	type result struct {
		status  int
		session sessionResponse
	}
	results := make(chan result, tabs)
	var wg sync.WaitGroup
	for i := 0; i < tabs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var session sessionResponse
			status := client.do("POST", "/api/account/session", map[string]any{}, &session)
			results <- result{status, session}
		}()
	}
	wg.Wait()
	close(results)
	var first sessionResponse
	for got := range results {
		if got.status != http.StatusOK || got.session.Account == nil {
			t.Fatalf("bootstrap: status=%d session=%+v", got.status, got.session)
		}
		if first.Account == nil {
			first = got.session
		}
		if got.session.Account.ID != first.Account.ID || len(got.session.Workspaces) != 1 {
			t.Fatalf("bootstrap created inconsistent account scopes: %+v", got.session)
		}
	}
	var replay sessionResponse
	if status := client.do("POST", "/api/signup", map[string]string{"name": "Obsolete", "organization": "Old pending workspace"}, &replay); status != http.StatusOK {
		t.Fatalf("legacy replay status=%d", status)
	}
	if replay.Account == nil || *replay.Account != *first.Account {
		t.Fatalf("legacy replay changed account: first=%+v replay=%+v", first.Account, replay.Account)
	}
	f := dbtest.New(t)
	var count int
	if err := f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM organization_memberships WHERE user_id=$1`, first.User.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("membership count=%d err=%v", count, err)
	}
}

func TestIntegrationAccountSessionRejectsScopeInputAndReusesExisting(t *testing.T) {
	base := newTestServer(t)
	client := newClient(t, base)
	if status := client.do("POST", "/api/account/session", map[string]any{}, nil); status != http.StatusUnauthorized {
		t.Fatalf("anonymous bootstrap status=%d", status)
	}
	existing := createWorkspace(t, client, unique(t, "account-existing")+"@example.com", "Existing Person", unique(t, "Existing account"))
	for _, input := range []any{map[string]string{"org": existing.Account.ID}, map[string]string{"organization": "Another account"}, []string{}, "", nil} {
		if status := client.do("POST", "/api/account/session", input, nil); status != http.StatusBadRequest {
			t.Fatalf("invalid bootstrap body %T status=%d", input, status)
		}
	}
	var session sessionResponse
	if status := client.do("POST", "/api/account/session", map[string]any{}, &session); status != http.StatusOK || session.Account == nil || *session.Account != *existing.Account {
		t.Fatalf("existing account lost: status=%d session=%+v", status, session)
	}
}

func TestIntegrationAccountsWithIdenticalNamesDoNotCollide(t *testing.T) {
	base := newTestServer(t)
	var accountIDs []string
	for i := 0; i < 2; i++ {
		client := newClient(t, base)
		client.signInAs(unique(t, "same-account-name")+"@example.com", "Same Name")
		var session sessionResponse
		if status := client.do("POST", "/api/account/session", map[string]any{}, &session); status != http.StatusOK || session.Account == nil {
			t.Fatalf("same name bootstrap status=%d", status)
		}
		accountIDs = append(accountIDs, session.Account.ID)
	}
	if accountIDs[0] == accountIDs[1] {
		t.Fatal("different people shared the same account")
	}
	// Old tabs also cannot make a display name a global login prerequisite.
	first := createWorkspace(t, newClient(t, base), unique(t, "legacy-name")+"@example.com", "Same Name", "Same Business Name")
	second := createWorkspace(t, newClient(t, base), unique(t, "legacy-name")+"@example.com", "Same Name", "Same Business Name")
	if first.Account.ID == second.Account.ID {
		t.Fatal("legacy onboarding merged people with the same business name")
	}
}

func TestIntegrationAccountSelectionRequiresCurrentMembership(t *testing.T) {
	base := newTestServer(t)
	client := newClient(t, base)
	owned := createWorkspace(t, client, unique(t, "select-account")+"@example.com", "Owner", unique(t, "Account"))
	for _, invalid := range []string{"", "malformed"} {
		if status := client.do("POST", "/api/account/select", map[string]string{"account_id": invalid}, nil); status != http.StatusBadRequest {
			t.Fatalf("invalid selection status=%d", status)
		}
	}
	if status := client.do("POST", "/api/account/select", map[string]string{"account_id": ids.New()}, nil); status != http.StatusForbidden {
		t.Fatalf("foreign selection status=%d", status)
	}
	var session sessionResponse
	if status := client.do("POST", "/api/account/select", map[string]string{"account_id": owned.Account.ID}, &session); status != http.StatusOK || session.Account == nil || session.Account.ID != owned.Account.ID {
		t.Fatalf("owned selection: status=%d session=%+v", status, session)
	}
}

func TestIntegrationInactiveAccountSessionFailsWithoutCreatingAnother(t *testing.T) {
	base := newTestServer(t)
	client := newClient(t, base)
	owned := createWorkspace(t, client, unique(t, "inactive-account")+"@example.com", "Owner", unique(t, "Inactive account"))
	f := dbtest.New(t)
	if _, err := f.Pool.Exec(context.Background(), `UPDATE organizations SET status='suspended' WHERE id=$1`, owned.Account.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if status := client.do("POST", "/api/account/session", map[string]any{}, nil); status != http.StatusForbidden {
			t.Fatalf("inactive bootstrap status=%d", status)
		}
	}
	if status := client.do("GET", "/api/me", nil, nil); status != http.StatusForbidden {
		t.Fatalf("inactive session projection status=%d", status)
	}
	var count int
	if err := f.Pool.QueryRow(context.Background(), `SELECT count(*) FROM organization_memberships WHERE user_id=$1`, owned.User.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("inactive account membership count=%d err=%v", count, err)
	}
}
