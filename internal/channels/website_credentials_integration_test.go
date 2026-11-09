//go:build integration

package channels

import (
	"context"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationWebsiteIdentityCredentialCanBeCreatedAndRotated(t *testing.T) {
	fixture := dbtest.New(t)
	ctx := context.Background()
	orgID, accountID := ids.New(), ids.New()
	fixture.Exec(t, ctx, `INSERT INTO organizations(id,name,slug,status) VALUES($1::uuid,'Website credential integration',$2,'active')`, orgID, "website-credential-"+accountID)
	fixture.Exec(t, ctx, `INSERT INTO channel_accounts(id,org_id,channel,provider,status,from_address,settings)
		VALUES($1::uuid,$2::uuid,'website','website_api','active',$3,$4::jsonb)`,
		accountID, orgID, "website-"+accountID, `{"allowed_origins":["https://shop.example.test"]}`)

	repository, err := NewPostgresRepository(fixture.DB.Querier(), fixture.DB)
	if err != nil {
		t.Fatal(err)
	}
	for _, ciphertext := range []string{"enc:v1:first", "enc:v1:rotated"} {
		if err := repository.SetCredential(ctx, orgID, accountID, "website_identity_hmac", ciphertext); err != nil {
			t.Fatalf("SetCredential(%q): %v", ciphertext, err)
		}
	}
	credentials, err := repository.Credentials(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	if len(credentials) != 1 || credentials["website_identity_hmac"] != "enc:v1:rotated" {
		t.Fatalf("stored website credential = %#v", credentials)
	}
}
