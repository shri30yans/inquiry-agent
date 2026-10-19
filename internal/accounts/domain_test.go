package accounts

import (
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
)

func TestPrincipalIncludesOnlyActiveMemberships(t *testing.T) {
	memberships := []Membership{
		{OrgID: "active", Role: identity.RoleAgent, Status: MembershipActive},
		{OrgID: "invited", Role: identity.RoleOwner, Status: MembershipInvited},
		{OrgID: "revoked", Role: identity.RoleOwner, Status: MembershipRevoked},
	}
	principal := principalForMemberships("user", "Member", memberships)
	if got := principal.OrgIDs(); len(got) != 1 || got[0] != "active" {
		t.Fatalf("active organization scopes = %v, want [active]", got)
	}
}

func TestBlocksOwnerRemoval(t *testing.T) {
	ownerA := Membership{ID: "m-a", Role: identity.RoleOwner, Status: MembershipActive}
	ownerB := Membership{ID: "m-b", Role: identity.RoleOwner, Status: MembershipActive}
	agent := Membership{ID: "m-c", Role: identity.RoleAgent, Status: MembershipActive}
	invited := Membership{ID: "m-d", Role: identity.RoleOwner, Status: MembershipInvited}
	revoked := Membership{ID: "m-e", Role: identity.RoleOwner, Status: MembershipRevoked}

	cases := []struct {
		name   string
		target Membership
		to     identity.Role
		status MembershipStatus
		owners []Membership
		want   bool
	}{
		{"demote last owner", ownerA, identity.RoleAdmin, MembershipActive, []Membership{ownerA}, true},
		{"revoke last owner", ownerA, identity.RoleOwner, MembershipRevoked, []Membership{ownerA}, true},
		{"another active owner remains", ownerA, identity.RoleAdmin, MembershipActive, []Membership{ownerA, ownerB}, false},
		{"revoke one of two owners", ownerA, identity.RoleOwner, MembershipRevoked, []Membership{ownerA, ownerB}, false},
		{"owner remains owner", ownerA, identity.RoleOwner, MembershipActive, []Membership{ownerA}, false},
		{"non-owner change", agent, identity.RoleAdmin, MembershipActive, []Membership{ownerA}, false},
		{"revoke non-owner", agent, identity.RoleAgent, MembershipRevoked, []Membership{ownerA}, false},
		{"invited owner is not fallback", ownerA, identity.RoleAdmin, MembershipActive, []Membership{ownerA, invited}, true},
		{"revoked owner is not fallback", ownerA, identity.RoleAdmin, MembershipActive, []Membership{ownerA, revoked}, true},
		{"self-demote with another owner", ownerB, identity.RoleAgent, MembershipActive, []Membership{ownerA, ownerB}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := BlocksOwnerRemoval(tc.target, tc.to, tc.status, tc.owners); got != tc.want {
				t.Fatalf("BlocksOwnerRemoval() = %v, want %v", got, tc.want)
			}
		})
	}
}
