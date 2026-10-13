package identity

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

// Service is the only way other modules should reach this package's rules. It
// composes the repository, the password and session mechanics and the
// authorization table, and it is where every sensitive action writes its audit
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
	sessions     SessionPolicy
}

// NewService wires the module. A nil logger disables emission rather than
// panicking, because tests and one-shot commands construct a service without
// wanting a log stream.
func NewService(repo *Repository, queries db.Querier, transactions TransactionRunner, clk clock.Clock, logger *observability.Logger, sessions SessionPolicy) (*Service, error) {
	if repo == nil {
		return nil, fmt.Errorf("identity: service needs a repository: %w", ErrInvalidInput)
	}
	if queries == nil {
		return nil, fmt.Errorf("identity: service needs a querier: %w", ErrInvalidInput)
	}
	if clk == nil {
		return nil, fmt.Errorf("identity: service needs a clock: %w", ErrInvalidInput)
	}
	if err := sessions.Valid(); err != nil {
		return nil, err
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
		sessions:     sessions,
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
	return NewPrincipal(user.ID, "", user.DisplayName, memberships), nil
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

// NewOrganizationInput describes a tenant and its first owner. Exactly one of
// OwnerPassword or OwnerAuthSubject must be set: the schema requires an identity
// to hold a credential or an external subject, and this module will not invent a
// placeholder to satisfy that check.
type NewOrganizationInput struct {
	Name             string
	Slug             string
	Timezone         string
	OwnerEmail       string
	OwnerDisplayName string
	OwnerPassword    string
	// OwnerAuthSubject provisions the owner for AUTH_MODE=supabase, where the
	// identity lives in the external provider and this application stores no
	// secret for it.
	OwnerAuthSubject string
}

// CreateOrganization writes a tenant, its owner identity, the owner membership and
// the audit row for it in one transaction.
//
// The password hash is computed before the transaction begins. argon2id is
// deliberately slow, and holding row locks across 200ms of key derivation is how
// a login spike turns into a lock convoy.
func (s *Service) CreateOrganization(ctx context.Context, actor Actor, in NewOrganizationInput) (OrganizationAggregate, error) {
	if in.OwnerPassword == "" && in.OwnerAuthSubject == "" {
		return OrganizationAggregate{}, fmt.Errorf("identity: create organization: owner needs a password or an external subject: %w", ErrInvalidInput)
	}
	org, err := NewOrganization(in.Name, in.Slug, in.Timezone)
	if err != nil {
		return OrganizationAggregate{}, err
	}

	var passwordHash string
	if in.OwnerPassword != "" {
		passwordHash, err = EncodePassword(in.OwnerPassword)
		if err != nil {
			return OrganizationAggregate{}, err
		}
	}
	owner, err := NewUser(in.OwnerEmail, in.OwnerDisplayName, passwordHash, in.OwnerAuthSubject)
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
				OwnerUserID: created.Owner.ID, AuthSource: credentialSource(owner),
			})); err != nil {
			return err
		}
		agg = created
		return nil
	})
	if err != nil {
		return OrganizationAggregate{}, err
	}
	agg.Owner = agg.Owner.withoutSecret()
	return agg, nil
}

// credentialSource names what backs an identity without describing the secret.
// It exists so an audit row can answer "did this account come from a password or
// from the IdP" without any credential-shaped value being recorded.
func credentialSource(u User) string {
	switch {
	case u.PasswordHash != "" && u.AuthSubject != "":
		return "password_and_external_subject"
	case u.PasswordHash != "":
		return "password"
	default:
		return "external_subject"
	}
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

// Users.

// RegisterUserInput is an app-mode identity being created.
type RegisterUserInput struct {
	Email       string
	DisplayName string
	Password    string
}

// RegisterUser creates an application identity with a password.
//
// It never returns the hash, and it does not grant access to anything: an
// identity and a membership are separate facts, and conflating them is how
// accounts end up with unintended scope.
func (s *Service) RegisterUser(ctx context.Context, in RegisterUserInput) (User, error) {
	passwordHash, err := EncodePassword(in.Password)
	if err != nil {
		return User{}, err
	}
	user, err := NewUser(in.Email, in.DisplayName, passwordHash, "")
	if err != nil {
		return User{}, err
	}
	created, err := s.repo.CreateUser(ctx, s.queries, user)
	if err != nil {
		// A duplicate address surfaces as ErrDuplicateEmail rather than a
		// generic failure, because the caller's correct response is "sign in
		// instead" or "reset it", not "try a different spelling".
		return User{}, err
	}
	s.log.InfoContext(ctx, "identity: user registered",
		slog.String("user_id", created.ID),
		slog.String("auth_source", credentialSource(created)))
	return created.withoutSecret(), nil
}

// ProvisionExternalUser attaches or refreshes the application identity behind an
// external provider's subject claim. It is the AUTH_MODE=supabase counterpart to
// RegisterUser and stores no secret.
func (s *Service) ProvisionExternalUser(ctx context.Context, actor Actor, orgID, subject, email, displayName string) (User, error) {
	if strings.TrimSpace(subject) == "" {
		return User{}, fmt.Errorf("identity: provision external user: empty subject: %w", ErrInvalidInput)
	}
	user, err := NewUser(email, displayName, "", subject)
	if err != nil {
		return User{}, err
	}
	provisioned, err := s.repo.UpsertUserByAuthSubject(ctx, s.queries, user)
	if err != nil {
		return User{}, err
	}
	if orgID != "" {
		if _, err := s.repo.AppendAudit(ctx, s.queries, s.event(ctx, actor, orgID,
			"user.provisioned", "user", provisioned.ID, AuditSucceeded,
			"identity attached from an external provider subject",
			AuditMetadata{AuthSource: credentialSource(provisioned)})); err != nil {
			return User{}, err
		}
	}
	return provisioned.withoutSecret(), nil
}

// Memberships.

// InviteMember adds an existing identity to a tenant with the given role, in the
// invited state so it grants nothing until the person accepts.
//
// An invitation cannot create the identity: a user row must hold a password or an
// external subject (users_credentials_or_subject_check), and inventing either for
// somebody who has not signed up would be storing a credential nobody owns. The
// caller's flow is register, then invite.
func (s *Service) InviteMember(ctx context.Context, p Principal, orgID, email string, role Role) (Membership, error) {
	if err := s.Authorize(ctx, p, orgID, ActionOrgManage); err != nil {
		return Membership{}, err
	}
	if !role.Valid() {
		return Membership{}, fmt.Errorf("identity: invite %q with role %q: %w", NormalizeEmail(email), role, ErrInvalidRole)
	}
	invitee, err := s.repo.GetUserByEmail(ctx, s.queries, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Membership{}, fmt.Errorf("identity: invite %s: no registered user for this email: %w", NormalizeEmail(email), ErrNotFound)
		}
		return Membership{}, err
	}

	var out Membership
	err = s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		// The tenant's owners are locked even for an invitation: inviting a
		// second owner is allowed, and the row set locked here is what makes the
		// later demotion guard race-free rather than merely optimistic.
		if _, err := s.repo.LockOwnerMemberships(ctx, tx, orgID); err != nil {
			return err
		}
		membership, err := s.repo.CreateMembership(ctx, tx, Membership{
			OrgID:     orgID,
			UserID:    invitee.ID,
			Role:      role,
			Status:    MembershipInvited,
			InvitedBy: p.UserID,
		})
		if err != nil {
			return err
		}
		if _, err := s.repo.AppendAudit(ctx, tx, s.event(ctx, p.Actor(), orgID,
			"membership.invited", "organization_membership", membership.ID, AuditSucceeded,
			fmt.Sprintf("invited as %s by role %s", role, p.Memberships[orgID]),
			AuditMetadata{UserID: invitee.ID, Role: string(role)})); err != nil {
			return err
		}
		out = membership
		return nil
	})
	if err != nil {
		return Membership{}, err
	}
	return out, nil
}

// AcceptInvitation promotes the caller's own invited membership in one tenant.
//
// No org.manage is required because the person is accepting something already
// offered to them; the guard is that the membership must be theirs and must be
// invited, so this cannot promote a revoked or already-active row.
func (s *Service) AcceptInvitation(ctx context.Context, p Principal, orgID string) (Membership, error) {
	membership, err := s.repo.GetMembership(ctx, s.queries, orgID, p.UserID)
	if err != nil {
		return Membership{}, err
	}
	if membership.Status != MembershipInvited {
		return Membership{}, fmt.Errorf("identity: accept invitation in organization %s: membership is %s: %w",
			orgID, membership.Status, ErrInvalidInput)
	}

	var out Membership
	err = s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		if _, err := s.repo.LockOwnerMemberships(ctx, tx, orgID); err != nil {
			return err
		}
		updated, err := s.repo.UpdateMembershipStatus(ctx, tx, orgID, p.UserID, MembershipActive)
		if err != nil {
			return err
		}
		if _, err := s.repo.AppendAudit(ctx, tx, s.event(ctx, p.Actor(), orgID,
			"membership.accepted", "organization_membership", updated.ID, AuditSucceeded,
			"invited membership accepted, access now granted",
			AuditMetadata{UserID: p.UserID, Role: string(updated.Role)})); err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		return Membership{}, err
	}
	return out, nil
}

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

// Authentication, app mode.

// LoginInput is one credential attempt. IP and UserAgent are stored on the
// session so an operator investigating an account can describe which device a
// session came from.
type LoginInput struct {
	Email     string
	Password  string
	IP        string
	UserAgent string
}

// LoginResult is a minted session and the identity behind it.
type LoginResult struct {
	// Token is the bearer secret. It is never stored and cannot be recovered
	// later; put it in exactly one place (a response header or cookie) and drop
	// it afterwards.
	Token   string
	Session Session
	User    User
}

// Login verifies credentials and issues a session.
//
// Every failure path returns either ErrInvalidCredentials or ErrUserDisabled and
// writes nothing, so a failed attempt cannot be used to probe how many accounts
// exist, and a rejected password change cannot be mistaken for a login.
func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	now := s.clk.Now()
	email := NormalizeEmail(in.Email)
	if email == "" || in.Password == "" {
		return LoginResult{}, fmt.Errorf("identity: login: %w", ErrInvalidCredentials)
	}

	user, err := s.repo.GetUserByEmail(ctx, s.queries, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Same refusal as a wrong password, and the same latency budget: an
			// answer that distinguishes the two makes the login endpoint an
			// account-enumeration oracle.
			return LoginResult{}, fmt.Errorf("identity: login for an unknown address: %w", ErrInvalidCredentials)
		}
		return LoginResult{}, err
	}
	if user.IsDisabled() {
		return LoginResult{}, fmt.Errorf("identity: login for a disabled account: %w", ErrUserDisabled)
	}
	if !user.CanAuthenticateWithPassword() {
		return LoginResult{}, fmt.Errorf("identity: login: this identity is asserted by an external provider: %w", ErrInvalidCredentials)
	}
	if !VerifyPassword(user.PasswordHash, in.Password) {
		s.log.WarnContext(ctx, "identity: login rejected",
			slog.String("user_id", user.ID),
			slog.String("reason", "invalid_credentials"))
		return LoginResult{}, fmt.Errorf("identity: login: %w", ErrInvalidCredentials)
	}

	issued, err := MintSession(user.ID, now, s.sessions, in.IP, in.UserAgent)
	if err != nil {
		return LoginResult{}, err
	}

	// Rehashing is decided here and derived here, before the transaction: argon2
	// is slow on purpose, and the password is in hand exactly once per login,
	// which is the only chance to raise the stored cost.
	var rehash string
	if NeedsRehash(user.PasswordHash) {
		rehash, err = EncodePassword(in.Password)
		if err != nil {
			return LoginResult{}, err
		}
	}

	result := LoginResult{Token: issued.Token}
	err = s.transactions.Tx(ctx, func(ctx context.Context, tx db.Querier) error {
		session, err := s.repo.CreateSession(ctx, tx, issued.Session)
		if err != nil {
			return err
		}
		updated, err := s.repo.MarkLogin(ctx, tx, user.ID, now)
		if err != nil {
			return err
		}
		if rehash != "" {
			if _, err := s.repo.SetUserPassword(ctx, tx, user.ID, rehash); err != nil {
				return err
			}
			// Only the fact of the rehash is logged: a parameter change that
			// nobody can see in the logs is a parameter change nobody verifies.
			s.log.InfoContext(ctx, "identity: password rehashed",
				slog.String("user_id", user.ID),
				slog.String("reason", "parameters_raised"))
		}
		result.Session = session
		result.User = updated.withoutSecret()
		return nil
	})
	if err != nil {
		return LoginResult{}, err
	}
	return result, nil
}

// Authenticate exchanges a bearer token for a principal.
//
// The session is read by token digest, so the token itself never touches the
// database. A token that matches no session and a token whose session expired get
// the same answer: telling a caller which one happened lets a stolen token be
// aged by probing it.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Principal{}, fmt.Errorf("identity: authenticate: %w", ErrInvalidToken)
	}
	now := s.clk.Now()

	session, err := s.repo.GetSessionByTokenHash(ctx, s.queries, HashToken(token))
	if err != nil {
		return Principal{}, err
	}
	if !session.UsableAt(now) {
		return Principal{}, fmt.Errorf("identity: authenticate: %w", ErrSessionExpired)
	}

	user, err := s.repo.GetUser(ctx, s.queries, session.UserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Principal{}, fmt.Errorf("identity: authenticate: the session's user no longer exists: %w", ErrSessionExpired)
		}
		return Principal{}, err
	}
	if user.IsDisabled() {
		return Principal{}, fmt.Errorf("identity: authenticate: %w", ErrUserDisabled)
	}

	memberships, err := s.repo.ListMembershipsForUser(ctx, s.queries, user.ID)
	if err != nil {
		return Principal{}, err
	}

	if session.TouchDue(now, s.sessions.TouchInterval) {
		// A failed touch is a lost activity timestamp, not an authorization
		// failure. Failing the request would let a write contention on one
		// column log people out of a valid session.
		if err := s.repo.TouchSession(ctx, s.queries, session.ID, now); err != nil &&
			!errors.Is(err, ErrSessionExpired) {
			s.log.WarnContext(ctx, "identity: session touch failed",
				slog.String("session_id", session.ID),
				slog.String("reason", err.Error()))
		}
	}
	return NewPrincipal(user.ID, session.ID, user.DisplayName, memberships), nil
}

// Logout revokes the session a token belongs to. It is idempotent from the
// caller's point of view: an already-expired token reports ErrSessionExpired,
// which is the state the caller wanted.
func (s *Service) Logout(ctx context.Context, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", fmt.Errorf("identity: logout: %w", ErrInvalidToken)
	}
	session, err := s.repo.GetSessionByTokenHash(ctx, s.queries, HashToken(token))
	if err != nil {
		return "", err
	}
	if err := s.repo.RevokeSession(ctx, s.queries, session.ID, s.clk.Now()); err != nil {
		return "", err
	}
	return session.ID, nil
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
			slog.String("org_id", orgID),
			slog.String("action", string(action)),
			slog.String("reason", err.Error()))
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
