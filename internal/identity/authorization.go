package identity

import (
	"fmt"
	"slices"
	"strings"
)

// Action is a verb the application authorizes. The vocabulary lives here and
// nowhere else: each authenticated API handler asks
// "may this principal perform this Action" against the same table.
type Action string

const (
	ActionInboxRead        Action = "inbox.read"
	ActionInboxReply       Action = "inbox.reply"
	ActionChannelManage    Action = "channel.manage"
	ActionAssistantManage  Action = "assistant.manage"
	ActionOrgManage        Action = "org.manage"
	ActionPipelineRead     Action = "pipeline.read"
	ActionPipelineWrite    Action = "pipeline.write"
	ActionKnowledgeRead    Action = "knowledge.read"
	ActionKnowledgeManage  Action = "knowledge.manage"
	ActionAutomationRead   Action = "automation.read"
	ActionAutomationManage Action = "automation.manage"
	ActionContactsRead     Action = "contacts.read"
	ActionContactsManage   Action = "contacts.manage"
	ActionAnalyticsRead    Action = "analytics.read"
	ActionSavedViewsManage Action = "saved_views.manage"
)

// AllActions returns the complete authorized vocabulary in stable order.
func AllActions() []Action {
	return []Action{
		ActionAssistantManage, ActionChannelManage, ActionInboxRead,
		ActionInboxReply, ActionOrgManage, ActionPipelineRead, ActionPipelineWrite, ActionKnowledgeRead, ActionKnowledgeManage, ActionAutomationRead, ActionAutomationManage, ActionContactsRead, ActionContactsManage, ActionAnalyticsRead, ActionSavedViewsManage,
	}
}

// workActions are the permissions needed to handle customer conversations.
var workActions = []Action{
	ActionInboxRead,
	ActionInboxReply,
	ActionPipelineRead,
	ActionPipelineWrite,
	ActionKnowledgeRead,
	ActionAutomationRead,
	ActionContactsRead,
	ActionAnalyticsRead,
	ActionSavedViewsManage,
}

// manageActions let admins configure channels and assistant draft generation.
var manageActions = append(slices.Clone(workActions),
	ActionChannelManage,
	ActionAssistantManage,
	ActionKnowledgeManage,
	ActionAutomationManage,
	ActionContactsManage,
)

// Only an owner manages workspace membership and tenant configuration.
var controlActions = append(slices.Clone(manageActions), ActionOrgManage)

// rolePermissions is the only role -> action mapping in the codebase. Adding a
// permission means editing one of the three slices above or this table; a
// second copy anywhere else is the bug this file exists to prevent.
var rolePermissions = map[Role]map[Action]struct{}{
	RoleOwner: newActionSet(controlActions),
	RoleAdmin: newActionSet(manageActions),
	RoleAgent: newActionSet(workActions),
}

// newActionSet builds a lookup set from a slice.
func newActionSet(actions []Action) map[Action]struct{} {
	set := make(map[Action]struct{}, len(actions))
	for _, a := range actions {
		set[a] = struct{}{}
	}
	return set
}

// Permissions returns every action the role grants, sorted.
//
// An unknown role grants nothing rather than erroring: the zero value of Role
// appears in partially constructed values, and defaulting it to a permission
// set would be a privilege escalation.
func (r Role) Permissions() []Action {
	set := rolePermissions[r]
	out := make([]Action, 0, len(set))
	for a := range set {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Action) int { return strings.Compare(string(a), string(b)) })
	return out
}

// Allows reports whether the role grants the action.
func (r Role) Allows(action Action) bool {
	_, ok := rolePermissions[r][action]
	return ok
}

// IsAdmin reports whether the role carries management rights. Owner is an admin
// for this purpose: an owner who cannot manage channels would have to demote
// someone else to do their own tenant's configuration.
func (r Role) IsAdmin() bool { return r == RoleOwner || r == RoleAdmin }

// Principal is an authenticated caller plus the tenant scopes they hold. It is
// the only object the rest of the application should trust for "who is asking",
// and its membership map is the only legitimate source of an org id for a
// query: a handler that takes an org id from a path or a body must check it
// against Can before using it.
//
// SessionID is empty for a principal established by an external IdP token,
// because no app-issued session backs it.
type Principal struct {
	UserID    string
	SessionID string
	// DisplayName is carried for audit attribution and UI labelling; it is not
	// used in any decision.
	DisplayName string
	// Memberships maps org id -> role, holding only active memberships. An
	// invited or revoked membership is absent, so forgetting a status check in
	// a call site cannot grant access.
	Memberships map[string]Role
}

// NewPrincipal builds a principal from active memberships; non-active rows are
// dropped here rather than at every call site.
func NewPrincipal(userID, sessionID, displayName string, memberships []Membership) Principal {
	scoped := make(map[string]Role, len(memberships))
	for _, m := range memberships {
		if m.IsActive() {
			scoped[m.OrgID] = m.Role
		}
	}
	return Principal{UserID: userID, SessionID: sessionID, DisplayName: displayName, Memberships: scoped}
}

// Actor returns the attribution record for audit rows produced under this
// principal.
func (p Principal) Actor() Actor {
	return Actor{Type: ActorUser, ID: p.UserID, SessionID: p.SessionID}
}

// OrgIDs returns the tenants the principal belongs to, sorted so a UI or a log
// does not reorder between requests.
func (p Principal) OrgIDs() []string {
	out := make([]string, 0, len(p.Memberships))
	for orgID := range p.Memberships {
		out = append(out, orgID)
	}
	slices.Sort(out)
	return out
}

// RoleIn returns the principal's role in one tenant.
func (p Principal) RoleIn(orgID string) (Role, bool) {
	r, ok := p.Memberships[orgID]
	return r, ok
}

// IsMemberOf reports membership, independent of what is being asked.
func (p Principal) IsMemberOf(orgID string) bool {
	_, ok := p.Memberships[orgID]
	return ok
}

// Can reports whether this principal may perform the action in the named
// tenant. The org id is a parameter rather than a field because a principal is
// valid for several tenants: authorization is always relative to one.
func (p Principal) Can(orgID string, action Action) bool {
	role, ok := p.Memberships[orgID]
	if !ok {
		return false
	}
	return role.Allows(action)
}

// CanAny reports whether the action is available in at least one of the
// principal's tenants. Used by entry points that choose a tenant per request.
func (p Principal) CanAny(action Action) bool {
	for orgID := range p.Memberships {
		if p.Can(orgID, action) {
			return true
		}
	}
	return false
}

// IsAdmin reports whether the principal administers at least one organization.
// The application has no platform-wide role, so "admin" always means "admin of
// some tenant"; a caller that needs the qualifier must use IsAdminIn.
func (p Principal) IsAdmin() bool {
	for _, role := range p.Memberships {
		if role.IsAdmin() {
			return true
		}
	}
	return false
}

// IsAdminIn reports whether the principal administers the named tenant.
func (p Principal) IsAdminIn(orgID string) bool {
	role, ok := p.Memberships[orgID]
	return ok && role.IsAdmin()
}

// AdminOrgIDs lists the tenants the principal administers, sorted.
func (p Principal) AdminOrgIDs() []string {
	var out []string
	for orgID, role := range p.Memberships {
		if role.IsAdmin() {
			out = append(out, orgID)
		}
	}
	slices.Sort(out)
	return out
}

// Actor identifies who caused a service call, for the audit record. A Principal
// becomes an Actor once it is used to write; a worker or the platform itself is
// an Actor with no principal at all, which is why these are separate types.
type Actor struct {
	Type      ActorType
	ID        string
	SessionID string
	// RequestID and CorrelationID are filled from the request context when the
	// caller does not set them, so an audit row can be tied back to a log
	// stream after the fact.
	RequestID     string
	CorrelationID string
}

// SystemActor returns the actor for platform-initiated work such as seeding
// and retention.
func SystemActor(id string) Actor { return Actor{Type: ActorSystem, ID: id} }

// PermissionError explains a refusal well enough to act on: which tenant, which
// action, which role. A bare "permission denied" costs an operator a debugging
// session and an auditor a guess.
type PermissionError struct {
	OrgID  string
	Action Action
	Role   Role
	// Member distinguishes "this person is not in the tenant" from "they are,
	// but their role does not reach this action". Both refuse; only the log
	// record differs.
	Member bool
}

// Error names the tenant, the action and the role, because a denial is only useful
// if the reader can tell which grant is missing. It reports no identity, credential,
// or session material.
func (e *PermissionError) Error() string {
	if !e.Member {
		return fmt.Sprintf("identity: no membership in organization %s for action %s", e.OrgID, e.Action)
	}
	return fmt.Sprintf("identity: role %s in organization %s does not grant %s", e.Role, e.OrgID, e.Action)
}

// Is lets errors.Is(err, ErrPermissionDenied) and errors.Is(err, ErrNotMember)
// both match the corresponding shape, so callers keep using sentinels while the
// message carries the detail.
func (e *PermissionError) Is(target error) bool {
	if target == ErrPermissionDenied {
		return e.Member
	}
	return target == ErrNotMember && !e.Member
}
