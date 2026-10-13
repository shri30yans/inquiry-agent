// Package identity owns who a person is and what they may do: organizations, users,
// memberships, app-issued sessions, and the append-only audit log. It does not own HTTP
// transport, password-reset delivery, or provider OAuth exchange. Every tenant-scoped
// repository method takes an org id, and role -> action lives only in authorization.go.
package identity

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// OrgStatus is a tenant's lifecycle stage; text + CHECK avoids a locked enum migration when a stage is added.
type OrgStatus string

const (
	// OrgStatusDraft is the only starting state; automation cannot act until a human completes onboarding.
	OrgStatusDraft OrgStatus = "draft"
	// OrgStatusActive means the tenant is published and its automation may act.
	OrgStatusActive OrgStatus = "active"
	// OrgStatusSuspended freezes automation but keeps data readable for incident response.
	OrgStatusSuspended OrgStatus = "suspended"
	// OrgStatusArchived is the terminal, retention-managed state.
	OrgStatusArchived OrgStatus = "archived"
)

// OrgStatuses lists the stages accepted by the database CHECK.
func OrgStatuses() []OrgStatus {
	return []OrgStatus{OrgStatusDraft, OrgStatusActive, OrgStatusSuspended, OrgStatusArchived}
}

// Valid reports whether s is a status the schema will accept.
func (s OrgStatus) Valid() bool { return slices.Contains(OrgStatuses(), s) }

// RequiresOwner reports whether a stage needs an active owner: activation, when a tenant can first act on customer data.
func (s OrgStatus) RequiresOwner() bool { return s == OrgStatusActive }

// String implements fmt.Stringer for log and audit payloads.
func (s OrgStatus) String() string { return string(s) }

// Organization is one tenant.
type Organization struct {
	ID        string
	Name      string
	Slug      string
	Timezone  string
	Status    OrgStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

// slugPattern mirrors organizations_slug_key's CHECK in 0001_identity.sql, turning bad slugs into domain errors.
var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,58}[a-z0-9]$`)

// DefaultTimezone applies when a new workspace has no timezone preference.
const DefaultTimezone = "UTC"

// NewOrganization returns a draft organization with a freshly minted id.
func NewOrganization(name, slug, timezone string) (Organization, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 200 {
		return Organization{}, fmt.Errorf("identity: organization name must be 1..200 characters: %w", ErrInvalidInput)
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	if err := ValidateSlug(slug); err != nil {
		return Organization{}, err
	}
	if timezone == "" {
		timezone = DefaultTimezone
	}
	return Organization{
		ID:       ids.New(),
		Name:     name,
		Slug:     slug,
		Timezone: timezone,
		Status:   OrgStatusDraft,
	}, nil
}

// ValidateSlug reports whether slug is usable as a URL and support identifier.
func ValidateSlug(slug string) error {
	if !slugPattern.MatchString(slug) {
		return fmt.Errorf("identity: slug %q must match %s: %w", slug, slugPattern.String(), ErrInvalidInput)
	}
	return nil
}

// UserStatus is whether the application may authenticate this identity at all.
type UserStatus string

const (
	// UserActive is the normal state.
	UserActive UserStatus = "active"
	// UserDisabled blocks login without deleting the row, keeping audit attributable to this person.
	UserDisabled UserStatus = "disabled"
)

// Valid reports whether the value is one the schema accepts.
func (s UserStatus) Valid() bool { return s == UserActive || s == UserDisabled }

// User is an application identity, backed by local credentials, an external IdP subject, or both.
type User struct {
	ID           string
	Email        string
	DisplayName  string
	PasswordHash string
	AuthSubject  string
	Status       UserStatus
	LastLoginAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewUser builds a user; either secret alone suffices, since which one exists depends on AUTH_MODE.
func NewUser(email, displayName, passwordHash, authSubject string) (User, error) {
	email = NormalizeEmail(email)
	if email == "" {
		return User{}, fmt.Errorf("identity: user email is required: %w", ErrInvalidInput)
	}
	if passwordHash == "" && authSubject == "" {
		return User{}, fmt.Errorf("identity: user needs a password or an external subject: %w", ErrInvalidInput)
	}
	return User{
		ID:           ids.New(),
		Email:        email,
		DisplayName:  strings.TrimSpace(displayName),
		PasswordHash: passwordHash,
		AuthSubject:  authSubject,
		Status:       UserActive,
	}, nil
}

// HasCredentials reports whether this identity can present a secret of some
// kind, matching users_credentials_or_subject_check.
func (u User) HasCredentials() bool { return u.PasswordHash != "" || u.AuthSubject != "" }

// CanAuthenticateWithPassword reports whether app-mode credential login applies
// to this user. A user provisioned by an external IdP has no password, and
// telling them "wrong password" would be a lie about their own account.
func (u User) CanAuthenticateWithPassword() bool { return u.PasswordHash != "" }

// IsDisabled reports whether the account is blocked from logging in.
func (u User) IsDisabled() bool { return u.Status == UserDisabled }

// withoutSecret returns a copy safe to return to a caller or a log: a password
// hash that escapes this package is an offline cracking kit for that user.
func (u User) withoutSecret() User {
	u.PasswordHash = ""
	return u
}

// NormalizeEmail canonicalises the local form of an address. The column is
// citext, so the database would tolerate case; normalising here anyway keeps
// Go-side comparisons, audit payloads and cache keys agreeing with the unique
// index instead of depending on a column type's behaviour.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Role is the authorization level a membership grants inside one organization.
type Role string

const (
	// RoleOwner is accountable for the tenant: cannot be removed or demoted
	// while they are the last owner.
	RoleOwner Role = "owner"
	// RoleAdmin manages channels and assistant draft generation.
	RoleAdmin Role = "admin"
	// RoleAgent works the inbox and cannot change workspace settings.
	RoleAgent Role = "agent"
)

// Roles lists the roles accepted by the schema CHECK.
func Roles() []Role { return []Role{RoleOwner, RoleAdmin, RoleAgent} }

// Valid reports whether r is a role the schema accepts.
func (r Role) Valid() bool { return slices.Contains(Roles(), r) }

// String implements fmt.Stringer.
func (r Role) String() string { return string(r) }

// ParseRole converts stored text to a Role, refusing an unknown value rather
// than defaulting it: a role silently treated as "agent" (or "owner") is a
// permission bug that no test would catch.
func ParseRole(s string) (Role, error) {
	r := Role(strings.ToLower(strings.TrimSpace(s)))
	if !r.Valid() {
		return "", fmt.Errorf("identity: unknown role %q: %w", s, ErrInvalidRole)
	}
	return r, nil
}

// MembershipStatus is the lifecycle of a person's place in a tenant.
type MembershipStatus string

const (
	// MembershipInvited means the person exists but has not accepted yet; an
	// invited membership grants nothing.
	MembershipInvited MembershipStatus = "invited"
	// MembershipActive is the only status that authorizes.
	MembershipActive MembershipStatus = "active"
	// MembershipRevoked removes access while keeping the row, so audit history
	// stays attributable.
	MembershipRevoked MembershipStatus = "revoked"
)

// MembershipStatuses lists the values accepted by the schema CHECK.
func MembershipStatuses() []MembershipStatus {
	return []MembershipStatus{MembershipInvited, MembershipActive, MembershipRevoked}
}

// Valid reports whether s is a status the schema accepts.
func (s MembershipStatus) Valid() bool { return slices.Contains(MembershipStatuses(), s) }

// Membership binds a user to an organization with a role. It is the unit of
// tenancy: every authorization decision in the application resolves to one of
// these rows.
type Membership struct {
	ID        string
	OrgID     string
	UserID    string
	Role      Role
	Status    MembershipStatus
	InvitedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// IsActive reports whether this membership grants access right now.
func (m Membership) IsActive() bool { return m.Status == MembershipActive }

// Allows reports whether this membership permits the action.
func (m Membership) Allows(action Action) bool { return m.Role.Allows(action) }

// BlocksOwnerRemoval reports whether changing target would leave the
// organization without an owner.
//
// It is a pure function so the rule itself is testable without a database. The
// correctness of the guard is not: the owner list must be read from
// Repository.LockOwnerMemberships inside the same transaction as the change.
// Counting first and writing later, with no lock, is exactly how two concurrent
// demotions of two different owners both observe "2 owners" and both commit,
// leaving the tenant with none.
//
// A demotion of the last owner to a different role blocks; a revocation of any
// owner blocks while they are the only one; changing an owner's role to owner is
// a no-op and is allowed even when ownerCount is 1.
func BlocksOwnerRemoval(target Membership, to Role, toStatus MembershipStatus, owners []Membership) bool {
	if target.Role != RoleOwner {
		return false
	}
	keepsOwner := to == RoleOwner && toStatus != MembershipRevoked
	if keepsOwner {
		return false
	}
	// Other owners are those still holding the role and still active; an invited
	// or revoked owner cannot be the fallback, because an invited membership
	// grants nothing and a revoked one grants less.
	for _, m := range owners {
		if m.ID != target.ID && m.Role == RoleOwner && m.IsActive() {
			return false
		}
	}
	return true
}

// ActorType is the kind of thing responsible for an audited action. It is
// narrower than "who": the assistant, a worker and an approval each need a
// different explanation to an auditor.
type ActorType string

const (
	// ActorUser is a human acting through the API.
	ActorUser ActorType = "user"
	// ActorWorker is background execution with no human in the loop.
	ActorWorker ActorType = "worker"
	// ActorAgent is the LLM-driven assistant choosing a tool.
	ActorAgent ActorType = "agent"
	// ActorSystem is the platform itself (maintenance, retention, seeding).
	ActorSystem ActorType = "system"
	// ActorProvider is an inbound event from an external service.
	ActorProvider ActorType = "provider"
	// ActorApproval is a decision made through the approval queue.
	ActorApproval ActorType = "approval"
)

// ActorTypes lists the values accepted by the schema CHECK.
func ActorTypes() []ActorType {
	return []ActorType{ActorUser, ActorWorker, ActorAgent, ActorSystem, ActorProvider, ActorApproval}
}

// Valid reports whether t is an actor type the schema accepts.
func (t ActorType) Valid() bool { return slices.Contains(ActorTypes(), t) }

// AuditOutcome is the result of an audited action. "denied" is recorded
// explicitly: an authorization refusal is evidence, not an absence.
type AuditOutcome string

const (
	// AuditSucceeded is the normal result.
	AuditSucceeded AuditOutcome = "succeeded"
	// AuditFailed is an attempted action that did not complete.
	AuditFailed AuditOutcome = "failed"
	// AuditDenied is a refused action, usually by authorization.
	AuditDenied AuditOutcome = "denied"
	// AuditUnknown is a result that could not be determined (for example a
	// provider call that timed out mid-request).
	AuditUnknown AuditOutcome = "unknown"
)

// Valid reports whether o is an outcome the schema accepts.
func (o AuditOutcome) Valid() bool {
	return o == AuditSucceeded || o == AuditFailed || o == AuditDenied || o == AuditUnknown
}

// AuditEvent is one append-only record. audit_events has no UPDATE or DELETE
// path (a trigger rejects both), so this type is written once and never
// mutated.
type AuditEvent struct {
	ID            string
	OrgID         string
	ActorType     ActorType
	ActorID       string
	Action        string
	TargetType    string
	TargetID      string
	Outcome       AuditOutcome
	Reason        string
	CorrelationID string
	RequestID     string
	Metadata      AuditMetadata
	CreatedAt     time.Time
}

// AuditMetadata is the fixed metadata schema shared by the identity audit events.
type AuditMetadata struct {
	Slug         string   `json:"slug,omitempty"`
	Name         string   `json:"name,omitempty"`
	OwnerUserID  string   `json:"owner_user,omitempty"`
	AuthSource   string   `json:"auth_source,omitempty"`
	Status       string   `json:"status,omitempty"`
	UserID       string   `json:"user_id,omitempty"`
	Role         string   `json:"role,omitempty"`
	PreviousRole string   `json:"prev_role,omitempty"`
	Action       string   `json:"action,omitempty"`
	Actor        string   `json:"actor,omitempty"`
	Confidence   *float64 `json:"confidence,omitempty"`
}

// maxAuditActionLength mirrors audit_events_action_length_check.
const maxAuditActionLength = 200

// Validate rejects the values Postgres would refuse, so a caller learns about a
// bad audit payload from this package rather than from a constraint name.
func (e AuditEvent) Validate() error {
	if e.OrgID == "" {
		return fmt.Errorf("identity: audit event needs an org id: %w", ErrInvalidInput)
	}
	if strings.TrimSpace(e.Action) == "" {
		return fmt.Errorf("identity: audit event needs an action: %w", ErrInvalidInput)
	}
	if len(e.Action) > maxAuditActionLength {
		return fmt.Errorf("identity: audit action longer than %d: %w", maxAuditActionLength, ErrInvalidInput)
	}
	if !e.ActorType.Valid() {
		return fmt.Errorf("identity: audit actor type %q: %w", e.ActorType, ErrInvalidInput)
	}
	if !e.Outcome.Valid() {
		return fmt.Errorf("identity: audit outcome %q: %w", e.Outcome, ErrInvalidInput)
	}
	if strings.TrimSpace(e.TargetType) == "" {
		return fmt.Errorf("identity: audit event needs a target type: %w", ErrInvalidInput)
	}
	if err := ids.Validate(e.TargetID); err != nil {
		return fmt.Errorf("identity: audit target id: %w", err)
	}
	return nil
}

// validateID checks an identifier before it reaches a uuid column, so a caller
// gets a domain error rather than a Postgres type failure mid-transaction.
func validateID(s string) error { return ids.Validate(s) }
