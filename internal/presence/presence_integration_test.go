//go:build integration

package presence

import (
	"context"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationAvailabilityRequiresFreshHeartbeatAndAvailableStatus(t *testing.T) {
	f := dbtest.New(t)
	ctx := context.Background()
	org, user := ids.New(), ids.New()
	f.Exec(t, ctx, `INSERT INTO organizations(id,name,slug,status) VALUES($1::uuid,'Presence test',$2,'active')`, org, "presence-"+org)
	f.Exec(t, ctx, `INSERT INTO users(id,email,display_name) VALUES($1::uuid,$2,'Teammate')`, user, user+"@example.test")
	f.Exec(t, ctx, `INSERT INTO organization_memberships(org_id,user_id,role,status) VALUES($1::uuid,$2::uuid,'agent','active')`, org, user)
	repo, err := NewPostgresRepository(f.DB.Querier())
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(repo)
	if err != nil {
		t.Fatal(err)
	}

	if err := service.SetStatus(ctx, org, user, Available); err != nil {
		t.Fatal(err)
	}
	if available, err := service.AnyAvailable(ctx, org); err != nil || available {
		t.Fatalf("available=%v err=%v before heartbeat", available, err)
	}
	if err := service.Heartbeat(ctx, org, user); err != nil {
		t.Fatal(err)
	}
	if available, err := service.AnyAvailable(ctx, org); err != nil || !available {
		t.Fatalf("available=%v err=%v after heartbeat", available, err)
	}
	if err := service.SetStatus(ctx, org, user, Away); err != nil {
		t.Fatal(err)
	}
	if available, err := service.AnyAvailable(ctx, org); err != nil || available {
		t.Fatalf("available=%v err=%v after away", available, err)
	}
	if _, err := f.DB.Querier().Exec(ctx, `UPDATE organization_member_presence SET status='available',last_seen_at=now()-interval '3 minutes' WHERE org_id=$1::uuid AND user_id=$2::uuid`, org, user); err != nil {
		t.Fatal(err)
	}
	if available, err := service.AnyAvailable(ctx, org); err != nil || available {
		t.Fatalf("available=%v err=%v after stale heartbeat", available, err)
	}
}
