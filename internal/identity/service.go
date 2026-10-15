package identity

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

// Service is the only way other modules should reach this package's rules. It
// composes the repository and authorization rules, and it is where every sensitive action writes its audit
// row.
//
// Dependencies arrive through the constructor: a clock so expiry is testable, a
// logger so nothing reaches for a global, a Querier for single-statement reads,
// and a TransactionRunner for the flows that must commit as one unit.
type Service struct {
	repo         *Repository
	queries      db.Querier
	transactions TransactionRunner
	clk          clock.Clock
	log          *observability.Logger
}

// NewService wires the module. A nil logger disables emission rather than
// panicking, because tests and one-shot commands construct a service without
// wanting a log stream.
func NewService(repo *Repository, queries db.Querier, transactions TransactionRunner, clk clock.Clock, logger *observability.Logger) (*Service, error) {
	if repo == nil {
		return nil, fmt.Errorf("identity: service needs a repository: %w", ErrInvalidInput)
	}
	if queries == nil {
		return nil, fmt.Errorf("identity: service needs a querier: %w", ErrInvalidInput)
	}
	if clk == nil {
		return nil, fmt.Errorf("identity: service needs a clock: %w", ErrInvalidInput)
	}
	if transactions == nil {
		// A single statement can still run against a pool, but the flows that
		// need atomicity must be able to say so instead of half-committing.
		transactions = poolRunner{queries}
	}
	if logger == nil {
		logger = observability.NewLogger(observability.Options{
			Level:  "debug",
			JSON:   false,
			Writer: io.Discard,
		})
	}
	return &Service{
		repo:         repo,
		queries:      queries,
		transactions: transactions,
		clk:          clk,
		log:          logger.ForComponent("identity"),
	}, nil
}

// poolRunner is the fallback used when a caller has a pool but no transaction
// runner. It refuses rather than pretending a sequence of pool statements is a
// transaction: the flows that reach it would otherwise commit partially and
// report success.
type poolRunner struct {
	q db.Querier
}

// Tx never runs the function: without a runner there is no way to give the caller
// the atomicity its flow assumes, so a misconfigured service fails at the first
// multi-write operation instead of committing half of it.
func (p poolRunner) Tx(context.Context, func(ctx context.Context, tx db.Querier) error) error {
	return fmt.Errorf("identity: no transaction runner configured: %w", ErrInvalidInput)
}

// Repository exposes the SQL layer for callers that need a read this service does
// not wrap, such as the operator CLI. It is not an invitation to write: the
// methods that mutate state and produce evidence are on Service.
func (s *Service) Repository() *Repository { return s.repo }

// Principal returns the tenant scopes a user currently holds. Used after
// out-of-band membership changes and by flows that already hold an authenticated
// user id.
func (s *Service) Principal(ctx context.Context, userID string) (Principal, error) {
	user, err := s.repo.GetUser(ctx, s.queries, userID)
	if err != nil {
		return Principal{}, err
	}
	memberships, err := s.repo.ListMembershipsForUser(ctx, s.queries, user.ID)
	if err != nil {
		return Principal{}, err
	}
	return NewPrincipal(user.ID, user.DisplayName, memberships), nil
}

// Workspace is an organization as seen through one principal's membership.
type Workspace struct {
	Organization Organization
	Role         Role
}

// Workspaces lists the organizations the principal is an active member of,
// ordered by name.
func (s *Service) Workspaces(ctx context.Context, p Principal) ([]Workspace, error) {
	orgs, err := s.repo.ListOrganizations(ctx, s.queries, p.OrgIDs())
	if err != nil {
		return nil, err
	}
	out := make([]Workspace, 0, len(orgs))
	for _, org := range orgs {
		role, ok := p.RoleIn(org.ID)
		if !ok {
			continue
		}
		out = append(out, Workspace{Organization: org, Role: role})
	}
	return out, nil
}

// Tenant lifecycle.

// NewOrganizationInput describes a tenant and its first owner.
type NewOrganizationInput struct {
	Name             string
	Slug             string
	Timezone         string
	OwnerEmail       string
	OwnerDisplayName string
	OwnerAuthSubject string
}

// CreateOrganization writes a tenant, its owner identity, the owner membership and
// the audit row for it in one transaction.
func (s *Service) CreateOrganization(ctx context.Context, actor Actor, in NewOrganizationInput) (OrganizationAggregate, error) {
	if in.OwnerAuthSubject == "" {
		return OrganizationAggregate{}, fmt.Errorf("identity: create organization: owner subject required: %w", ErrInvalidInput)
	}
	org, err := NewOrganization(in.Name, in.Slug, in.Timezone)
	if err != nil {
		return OrganizationAggregate{}, err
	}

	owner, err := NewUser(in.OwnerEmail, in.OwnerDisplayName, in.OwnerAuthSubject)
	if err != nil {
		return OrganizationAggregate{}, err
	}

	var agg OrganizationAggregate
	err = s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		created, err := s.repo.CreateOrganizationWithOwner(ctx, tx, CreateOrganizationInput{
			Organization: org,
			Owner:        owner,
		})
		if err != nil {
			return err
		}
		if _, err := s.repo.AppendAudit(ctx, tx, s.event(ctx, actor, created.Organization.ID,
			"organization.created", "organization", created.Organization.ID, AuditSucceeded,
			"tenant provisioned with its first owner", AuditMetadata{
				Slug: created.Organization.Slug, Name: created.Organization.Name,
				OwnerUserID: created.Owner.ID, AuthSource: "supabase",
			})); err != nil {
			return err
		}
		agg = created
		return nil
	})
	if err != nil {
		return OrganizationAggregate{}, err
	}
	return agg, nil
}

// CreateOrganizationForUser is the compatibility entry point for account
// onboarding. It returns the stable existing account on retries.
func (s *Service) CreateOrganizationForUser(ctx context.Context, actor Actor, userID, name, _ string) (OrganizationAggregate, error) {
	if strings.TrimSpace(userID) == "" {
		return OrganizationAggregate{}, fmt.Errorf("identity: create account for user: user id required: %w", ErrInvalidInput)
	}
	account, err := s.ensureAccount(ctx, userID, name, actor)
	if err != nil {
		return OrganizationAggregate{}, err
	}
	user, err := s.repo.GetUser(ctx, s.queries, userID)
	if err != nil {
		return OrganizationAggregate{}, err
	}
	return OrganizationAggregate{Organization: account.Account, Owner: user, Membership: account.Membership}, nil
}

// SetOrganizationStatus moves a tenant between lifecycle stages, refusing to
// publish one with no owner.
func (s *Service) SetOrganizationStatus(ctx context.Context, p Principal, orgID string, status OrgStatus) (Organization, error) {
	if !status.Valid() {
		return Organization{}, fmt.Errorf("identity: set organization status %q: %w", status, ErrInvalidInput)
	}
	if err := s.Authorize(ctx, p, orgID, ActionOrgManage); err != nil {
		return Organization{}, err
	}

	var out Organization
	err := s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if status.RequiresOwner() {
			owners, err := s.repo.LockOwnerMemberships(ctx, tx, orgID)
			if err != nil {
				return err
			}
			if !hasActiveOwner(owners) {
				return fmt.Errorf("identity: activate organization %s: %w", orgID, ErrNoOwner)
			}
		}
		org, err := s.repo.UpdateOrganizationStatus(ctx, tx, orgID, status)
		if err != nil {
			return err
		}
		if _, err := s.repo.AppendAudit(ctx, tx, s.event(ctx, p.Actor(), orgID,
			"organization.status_changed", "organization", orgID, AuditSucceeded,
			fmt.Sprintf("status moved to %s by role %s", status, p.Memberships[orgID]),
			AuditMetadata{Status: string(status)})); err != nil {
			return err
		}
		out = org
		return nil
	})
	if err != nil {
		return Organization{}, err
	}
	return out, nil
}

// RequireActiveOrganization is the check a caller makes before doing work on
// behalf of a tenant. It lives here rather than inside Authorize because
// authorization is about a person and lifecycle is about the tenant: a suspended
// organization should still let its owner log in to read the audit trail, so the
// two concerns cannot share one gate.
func (s *Service) RequireActiveOrganization(ctx context.Context, orgID string) error {
	org, err := s.repo.GetOrganization(ctx, s.queries, orgID)
	if err != nil {
		return err
	}
	if org.Status != OrgStatusActive {
		return fmt.Errorf("identity: organization %s is %s: %w", org.ID, org.Status, ErrOrgInactive)
	}
	return nil
}

// Memberships.

// ChangeRole sets what a person may do inside one tenant.
func (s *Service) ChangeRole(ctx context.Context, p Principal, orgID, targetUserID string, to Role) (Membership, error) {
	if !to.Valid() {
		return Membership{}, fmt.Errorf("identity: change role in organization %s to %q: %w", orgID, to, ErrInvalidRole)
	}
	return s.changeMembership(ctx, p, orgID, targetUserID, opChangeRole, to, "")
}

// RevokeMembership removes a person's access to one tenant. The row is kept and
// marked revoked: deleting it would erase the link audit history uses to explain
// who did what.
func (s *Service) RevokeMembership(ctx context.Context, p Principal, orgID, targetUserID string) (Membership, error) {
	return s.changeMembership(ctx, p, orgID, targetUserID, opRevoke, "", MembershipRevoked)
}

// membershipOp selects which field of a membership changeMembership applies.
type membershipOp int

const (
	opChangeRole membershipOp = iota
	opRevoke
)

// changeMembership applies one membership mutation with the last-owner guard.
//
// The guard runs inside the transaction and reads owners through
// LockOwnerMemberships (SELECT ... FOR UPDATE). That ordering is the whole point:
// a count taken before the transaction, or a read without the lock, lets two
// concurrent demotions of two different owners both see "two owners" and both
// commit. With the lock, the second transaction waits, re-reads the owner set once
// the first has committed, and refuses.
//
// The audit row is written in the same transaction, so an accepted change and its
// evidence either both exist or neither does.
func (s *Service) changeMembership(ctx context.Context, p Principal, orgID, targetUserID string, op membershipOp, to Role, toStatus MembershipStatus) (Membership, error) {
	if err := s.Authorize(ctx, p, orgID, ActionOrgManage); err != nil {
		return Membership{}, err
	}
	auditAction, reasonPrefix := "membership.role_changed", "role"
	if op == opRevoke {
		auditAction, reasonPrefix = "membership.revoked", "status"
	}

	var out Membership
	err := s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		owners, err := s.repo.LockOwnerMemberships(ctx, tx, orgID)
		if err != nil {
			return err
		}
		target, err := s.repo.GetMembership(ctx, tx, orgID, targetUserID)
		if err != nil {
			return err
		}
		effectiveRole, effectiveStatus := target.Role, target.Status
		if op == opChangeRole {
			effectiveRole = to
		} else {
			effectiveStatus = toStatus
		}
		if BlocksOwnerRemoval(target, effectiveRole, effectiveStatus, owners) {
			return fmt.Errorf("identity: change membership of user %s in organization %s: last owner: %w",
				targetUserID, orgID, ErrLastOwner)
		}

		var (
			changed Membership
			from    = target.Role.String()
		)
		if op == opChangeRole {
			changed, err = s.repo.UpdateMembershipRole(ctx, tx, orgID, targetUserID, to)
		} else {
			changed, err = s.repo.UpdateMembershipStatus(ctx, tx, orgID, targetUserID, toStatus)
		}
		if err != nil {
			return err
		}

		if _, err := s.repo.AppendAudit(ctx, tx, s.event(ctx, p.Actor(), orgID,
			auditAction, "organization_membership", changed.ID, AuditSucceeded,
			fmt.Sprintf("%s changed from %s to %s by role %s", reasonPrefix, from, changed.Role.String()+"/"+string(changed.Status), p.Memberships[orgID]),
			AuditMetadata{
				UserID: changed.UserID, Role: string(changed.Role),
				Status: string(changed.Status), PreviousRole: from,
			})); err != nil {
			return err
		}
		out = changed
		return nil
	})
	if err != nil {
		return Membership{}, err
	}
	return out, nil
}

// ListMembers returns a tenant's memberships. The caller's authority to read them
// is the caller's concern (authorize with ActionOrgManage at the transport edge);
// this method is org-scoped by construction, so it cannot leak another tenant's
// roster.
func (s *Service) ListMembers(ctx context.Context, orgID string) ([]Membership, error) {
	return s.repo.ListMemberships(ctx, s.queries, orgID)
}

// ActiveMemberProfiles returns the user details visible in the workspace roster.
func (s *Service) ActiveMemberProfiles(ctx context.Context, orgID string) ([]MemberProfile, error) {
	return s.repo.ListActiveMemberProfiles(ctx, s.queries, orgID)
}

// Authorization.

// Authorize is the single question every handler asks: may this principal perform
// this action in this organization.
//
// It returns a *PermissionError describing the refusal, so errors.Is matches
// ErrNotMember for a stranger and ErrPermissionDenied for a member whose role does
// not reach the action. Denials are audited because a refusal is evidence: an
// member who cannot see the attempts has no way to notice someone probing for
// access.
//
// Grants are not audited here. Authorize runs on every request, including the
// polling an inbox UI does, and appending a row per granted request would turn
// read traffic into a write convoy on the audit table. The actions that matter are
// audited by the methods that perform them.
func (s *Service) Authorize(ctx context.Context, p Principal, orgID string, action Action) error {
	if p.UserID == "" {
		return fmt.Errorf("identity: authorize %s for an unauthenticated principal: %w", action, ErrPermissionDenied)
	}
	role, member := p.RoleIn(orgID)
	if member && role.Allows(action) {
		return nil
	}
	reason := "no membership in this organization"
	if member {
		reason = fmt.Sprintf("role %s does not grant %s", role, action)
	}
	perr := &PermissionError{OrgID: orgID, Action: action, Role: role, Member: member}
	if err := s.recordDenial(ctx, p, orgID, action, reason); err != nil {
		// The refusal stands. A missing audit row is an operational problem, and
		// hiding it would be worse than logging it; replacing the refusal with an
		// internal error would let an attacker turn a denial into a signal.
		s.log.ErrorContext(ctx, "identity: denial was not audited",
			"org_id", orgID,
			"action", string(action),
			"reason", err.Error())
	}
	return perr
}

// recordDenial writes the audit row for a refused action.
func (s *Service) recordDenial(ctx context.Context, p Principal, orgID string, action Action, reason string) error {
	if orgID == "" {
		return fmt.Errorf("identity: record denial: %w", ErrInvalidInput)
	}
	_, err := s.repo.AppendAudit(ctx, s.queries, s.event(ctx, p.Actor(), orgID,
		"authorization.denied", "organization", orgID, AuditDenied, reason,
		AuditMetadata{
			Action: string(action), Actor: p.UserID, Role: p.Memberships[orgID].String(),
		}))
	return err
}

// hasActiveOwner reports whether any locked owner membership can act today.
func hasActiveOwner(owners []Membership) bool {
	for _, m := range owners {
		if m.Role == RoleOwner && m.IsActive() {
			return true
		}
	}
	return false
}

// event builds an audit row. Request and correlation identifiers come from the
// context when the actor does not carry them, so an audit record can be joined to
// the log stream and the inbound event that produced it without every caller
// having to remember to pass them.
func (s *Service) event(ctx context.Context, actor Actor, orgID, action, targetType, targetID string, outcome AuditOutcome, reason string, metadata AuditMetadata) AuditEvent {
	requestID := actor.RequestID
	if requestID == "" {
		requestID = observability.RequestIDFrom(ctx)
	}
	correlationID := actor.CorrelationID
	if correlationID == "" {
		correlationID = observability.CorrelationIDFrom(ctx)
	}
	if actor.Type == "" {
		actor.Type = ActorSystem
	}
	if outcome == "" {
		outcome = AuditSucceeded
	}
	return AuditEvent{
		OrgID:         orgID,
		ActorType:     actor.Type,
		ActorID:       actor.ID,
		Action:        action,
		TargetType:    targetType,
		TargetID:      targetID,
		Outcome:       outcome,
		Reason:        reason,
		CorrelationID: correlationID,
		RequestID:     requestID,
		Metadata:      metadata,
		CreatedAt:     s.clk.Now(),
	}
}
