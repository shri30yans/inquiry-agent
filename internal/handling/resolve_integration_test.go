//go:build integration

package handling

import (
	"context"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/dbtest"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func TestIntegrationResolveTakeoverRequiresTeammateReply(t *testing.T) {
	for _, test := range []struct {
		name          string
		teammateReply bool
		want          Path
	}{
		{name: "bot reply does not take over", want: PathHuman},
		{name: "teammate reply takes over", teammateReply: true, want: PathTakeover},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := dbtest.New(t)
			ctx := context.Background()
			fixture := newResolveFixture(t, f)
			orgID, userID, accountID := fixture.orgID, fixture.userID, fixture.accountID
			conversationID, inboundID := ids.New(), ids.New()
			f.Exec(t, ctx, `INSERT INTO conversations(id,org_id,account_id,channel) VALUES($1::uuid,$2::uuid,$3::uuid,'email')`, conversationID, orgID, accountID)
			f.Exec(t, ctx, `INSERT INTO messages(id,org_id,conversation_id,account_id,direction,channel,body_text,sent_at,created_at) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'inbound','email','Question',now(),now())`, inboundID, orgID, conversationID, accountID)
			f.Exec(t, ctx, `INSERT INTO messages(org_id,conversation_id,account_id,direction,channel,body_text,sent_at,created_at,delivery_status) VALUES($1::uuid,$2::uuid,$3::uuid,'outbound','email','Automated answer',now()+interval '1 minute',now()+interval '1 minute','delivered')`, orgID, conversationID, accountID)
			if test.teammateReply {
				f.Exec(t, ctx, `INSERT INTO conversation_activity_events(org_id,conversation_id,actor_user_id,kind,created_at) VALUES($1::uuid,$2::uuid,$3::uuid,'teammate_replied',now()+interval '1 minute')`, orgID, conversationID, userID)
			}
			resolver, err := NewPostgresResolver(f.DB.Querier())
			if err != nil {
				t.Fatal(err)
			}
			decision, err := resolver.Resolve(ctx, orgID, conversationID, inboundID)
			if err != nil {
				t.Fatal(err)
			}
			if decision.Path != test.want {
				t.Fatalf("Resolve path = %q, want %q", decision.Path, test.want)
			}
		})
	}
}
