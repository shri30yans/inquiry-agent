package identity

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// permissionMatrix is the expected authorization answer for every action and
// role, written out by hand.
//
// It duplicates rolePermissions deliberately: a table derived from the code under
// test would pass whatever the mapping says, including when someone widens it by
// accident. Reviewing this file is how a permission change gets noticed.
var permissionMatrix = []struct {
	action              Action
	agent, admin, owner bool
	why                 string
}{
	{ActionInboxRead, true, true, true, "answering a customer starts with reading it"},
	{ActionInboxReply, true, true, true, "the inbox is an agent's job"},
	{ActionPipelineRead, true, true, true, "pipeline work belongs to the whole customer team"},
	{ActionPipelineWrite, true, true, true, "pipeline updates are part of an agent's customer work"},
	{ActionKnowledgeRead, true, true, true, "agents need approved business facts while handling conversations"},
	{ActionKnowledgeManage, false, true, true, "knowledge approval changes facts the assistant may quote"},
	{ActionAutomationRead, true, true, true, "agents need to see active automations and run outcomes"},
	{ActionAutomationManage, false, true, true, "publishing automations changes how customer work is handled"},
	{ActionContactsRead, true, true, true, "agents need customer context while replying"},
	{ActionContactsManage, false, true, true, "editing shared customer records is an admin decision"},
	{ActionAnalyticsRead, true, true, true, "the whole team can see how the queue is performing"},
	{ActionSavedViewsManage, true, true, true, "everyone organizes their own queue views"},
	{ActionChannelManage, false, true, true, "connecting a mailbox changes what the assistant can touch"},
	{ActionAssistantManage, false, true, true, "an admin controls assistant draft generation"},
	{ActionOrgManage, false, false, true, "who belongs to the tenant is the owner's decision"},
}

func TestRolePermissionMatrix(t *testing.T) {
	if len(permissionMatrix) != len(AllActions()) {
		t.Fatalf("matrix covers %d actions but AllActions has %d: a new action needs a row here",
			len(permissionMatrix), len(AllActions()))
	}
	for _, tc := range permissionMatrix {
		want := map[Role]bool{RoleAgent: tc.agent, RoleAdmin: tc.admin, RoleOwner: tc.owner}
		for _, role := range Roles() {
			t.Run(string(role)+"/"+string(tc.action), func(t *testing.T) {
				if got := role.Allows(tc.action); got != want[role] {
					t.Fatalf("role %s allows %s = %v, want %v (%s)", role, tc.action, got, want[role], tc.why)
				}
			})
		}
	}
}

func TestUnknownRoleGrantsNothing(t *testing.T) {
	// The zero Role appears in partially built values. Defaulting it to any
	// permission set would be an escalation; granting nothing is the safe
	// direction for a mistake.
	for _, role := range []Role{"", "superuser", "Owner", "owner "} {
		if len(role.Permissions()) != 0 {
			t.Fatalf("role %q granted %v", role, role.Permissions())
		}
		for _, action := range AllActions() {
			if role.Allows(action) {
				t.Fatalf("role %q allows %s", role, action)
			}
		}
	}
	if _, err := ParseRole("superuser"); err == nil {
		t.Fatal("ParseRole accepted an unknown role")
	}
	if parsed, err := ParseRole("OWNER"); err != nil || parsed != RoleOwner {
		t.Fatalf("ParseRole(OWNER) = %q, %v; want owner", parsed, err)
	}
}

func TestPermissionsAreNested(t *testing.T) {
	// An admin must be able to do everything an agent can, and an owner
	// everything an admin can. A role losing a permission its junior holds is a
	// configuration bug that presents as a mysterious "permission denied" for the
	// most senior person in the tenant.
	agent := RoleAgent.Permissions()
	admin := RoleAdmin.Permissions()
	owner := RoleOwner.Permissions()

	for _, a := range agent {
		if !slices.Contains(admin, a) {
			t.Errorf("admin lost agent action %s", a)
		}
		if !slices.Contains(owner, a) {
			t.Errorf("owner lost agent action %s", a)
		}
	}
	for _, a := range admin {
		if !slices.Contains(owner, a) {
			t.Errorf("owner lost admin action %s", a)
		}
	}
	if len(owner) != len(AllActions()) {
		t.Errorf("owner grants %d actions, AllActions lists %d", len(owner), len(AllActions()))
	}
	if !slices.IsSorted(owner) {
		t.Error("Permissions() is not sorted: a caller diffing two role sets would flip between runs")
	}
}

func TestPrincipalAuthorization(t *testing.T) {
	principal := NewPrincipal("user-1", "session-1", "Test User", []Membership{
		{OrgID: "org-agent", UserID: "user-1", Role: RoleAgent, Status: MembershipActive},
		{OrgID: "org-admin", UserID: "user-1", Role: RoleAdmin, Status: MembershipActive},
		{OrgID: "org-owner", UserID: "user-1", Role: RoleOwner, Status: MembershipActive},
		// A revoked row and an invited row must not appear in the scope at all.
		{OrgID: "org-revoked", UserID: "user-1", Role: RoleOwner, Status: MembershipRevoked},
		{OrgID: "org-invited", UserID: "user-1", Role: RoleOwner, Status: MembershipInvited},
	})

	if got, want := principal.OrgIDs(), []string{"org-admin", "org-agent", "org-owner"}; !slices.Equal(got, want) {
		t.Fatalf("OrgIDs() = %v, want %v", got, want)
	}
	for _, orgID := range []string{"org-revoked", "org-invited", "org-stranger"} {
		if principal.IsMemberOf(orgID) {
			t.Errorf("principal is a member of %s", orgID)
		}
		if principal.Can(orgID, ActionInboxRead) {
			t.Errorf("principal can read the inbox in %s", orgID)
		}
	}
	if principal.Can("org-agent", ActionAssistantManage) {
		t.Error("agent granted assistant.manage")
	}
	if !principal.Can("org-admin", ActionAssistantManage) {
		t.Error("admin denied assistant.manage")
	}
	if principal.Can("org-admin", ActionOrgManage) {
		t.Error("admin granted org.manage")
	}
	if !principal.Can("org-owner", ActionOrgManage) {
		t.Error("owner denied org.manage")
	}
	if !principal.IsAdmin() {
		t.Error("IsAdmin() false for a principal who owns a tenant")
	}
	if !principal.IsAdminIn("org-admin") || principal.IsAdminIn("org-agent") {
		t.Error("IsAdminIn disagrees with the role table")
	}
	if got, want := principal.AdminOrgIDs(), []string{"org-admin", "org-owner"}; !slices.Equal(got, want) {
		t.Fatalf("AdminOrgIDs() = %v, want %v", got, want)
	}
	if !principal.CanAny(ActionOrgManage) {
		t.Error("CanAny denied an action the owner role grants")
	}
	empty := NewPrincipal("user-2", "", "Nobody", nil)
	if empty.IsAdmin() || empty.CanAny(ActionInboxRead) || len(empty.OrgIDs()) != 0 {
		t.Error("a principal with no memberships granted something")
	}
}

func TestPermissionErrorSentinels(t *testing.T) {
	// Both shapes must be findable with errors.Is, because callers branch on the
	// sentinel while logs need the detail.
	stranger := &PermissionError{OrgID: "org-1", Action: ActionInboxRead, Member: false}
	if !errors.Is(stranger, ErrNotMember) {
		t.Error("a non-member refusal did not match ErrNotMember")
	}
	if errors.Is(stranger, ErrPermissionDenied) {
		t.Error("a non-member refusal matched ErrPermissionDenied")
	}
	insufficient := &PermissionError{OrgID: "org-1", Action: ActionOrgManage, Role: RoleAgent, Member: true}
	if !errors.Is(insufficient, ErrPermissionDenied) {
		t.Error("an under-privileged refusal did not match ErrPermissionDenied")
	}
	if errors.Is(insufficient, ErrNotMember) {
		t.Error("an under-privileged refusal matched ErrNotMember")
	}
	// Wrapping keeps the sentinel reachable while the message stays specific.
	wrapped := errors.Join(insufficient, nil)
	if !errors.Is(wrapped, ErrPermissionDenied) {
		t.Error("a wrapped refusal lost its sentinel")
	}
	for _, e := range []error{stranger, insufficient} {
		if !strings.Contains(e.Error(), "org-1") {
			t.Errorf("error %q does not name the organization", e)
		}
	}
	if !strings.Contains(stranger.Error(), string(ActionInboxRead)) {
		t.Errorf("non-member error %q does not name the action", stranger)
	}
	if !strings.Contains(insufficient.Error(), string(RoleAgent)) {
		t.Errorf("under-privileged error %q does not name the role", insufficient)
	}
}

func TestBlocksOwnerRemoval(t *testing.T) {
	ownerA := Membership{ID: "m-a", OrgID: "org-1", UserID: "u-a", Role: RoleOwner, Status: MembershipActive}
	ownerB := Membership{ID: "m-b", OrgID: "org-1", UserID: "u-b", Role: RoleOwner, Status: MembershipActive}
	agentC := Membership{ID: "m-c", OrgID: "org-1", UserID: "u-c", Role: RoleAgent, Status: MembershipActive}
	invitedOwner := Membership{ID: "m-d", OrgID: "org-1", UserID: "u-d", Role: RoleOwner, Status: MembershipInvited}
	revokedOwner := Membership{ID: "m-e", OrgID: "org-1", UserID: "u-e", Role: RoleOwner, Status: MembershipRevoked}

	cases := []struct {
		name   string
		target Membership
		to     Role
		status MembershipStatus
		owners []Membership
		want   bool
		why    string
	}{
		{"demote last owner", ownerA, RoleAdmin, MembershipActive, []Membership{ownerA}, true,
			"the tenant would have no owner"},
		{"revoke last owner", ownerA, RoleOwner, MembershipRevoked, []Membership{ownerA}, true,
			"the tenant would have no owner"},
		{"demote one of two owners", ownerA, RoleAdmin, MembershipActive, []Membership{ownerA, ownerB}, false,
			"ownerB remains accountable"},
		{"revoke one of two owners", ownerA, RoleOwner, MembershipRevoked, []Membership{ownerA, ownerB}, false,
			"ownerB remains accountable"},
		{"owner keeps owner", ownerA, RoleOwner, MembershipActive, []Membership{ownerA}, false,
			"a no-op cannot strand a tenant"},
		{"demote an admin", agentC, RoleAdmin, MembershipActive, []Membership{ownerA}, false,
			"not an owner, so the guard is not engaged"},
		{"revoke an agent", agentC, RoleAgent, MembershipRevoked, []Membership{ownerA}, false,
			"not an owner, so the guard is not engaged"},
		{"last active owner plus an invited owner", ownerA, RoleAdmin, MembershipActive, []Membership{ownerA, invitedOwner}, true,
			"an invited membership grants nothing, so it is not a fallback owner"},
		{"last active owner plus a revoked owner", ownerA, RoleAdmin, MembershipActive, []Membership{ownerA, revokedOwner}, true,
			"a revoked row is not a fallback owner either"},
		{"demote self while another owner exists", ownerB, RoleAgent, MembershipActive, []Membership{ownerA, ownerB}, false,
			"self-demotion is allowed when the tenant keeps an owner"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := BlocksOwnerRemoval(tc.target, tc.to, tc.status, tc.owners); got != tc.want {
				t.Fatalf("BlocksOwnerRemoval = %v, want %v: %s", got, tc.want, tc.why)
			}
		})
	}
}
