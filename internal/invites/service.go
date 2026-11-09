package invites

import (
	"context"
	"fmt"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/clock"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
)

type TransactionRunner interface {
	Tx(context.Context, func(context.Context, db.Querier) error) error
}

type Authorizer interface {
	Authorize(context.Context, identity.Principal, string, identity.Action) error
}

type User struct {
	ID       string
	Disabled bool
}

type Organization struct {
	ID, Name   string
	Selectable bool
}

type Membership struct {
	ID, OrgID, UserID, InvitedBy string
	Role                         identity.Role
	Active                       bool
}

func (m Membership) IsActive() bool { return m.Active }

type AuditRecord struct {
	OrgID, ActorID, Action, TargetType, TargetID, Reason string
	RequestID, CorrelationID                             string
	Metadata                                             AuditMetadata
	CreatedAt                                            time.Time
}

type AuditMetadata struct {
	Role   string
	UserID string
}

// AccountAccess is the local port needed to grant and select an account during acceptance.
type AccountAccess interface {
	LockUser(context.Context, db.Querier, string) (User, error)
	LockMembership(context.Context, db.Querier, string, string) (Membership, error)
	LockOrganization(context.Context, db.Querier, string) (Organization, error)
	DefaultAccount(context.Context, db.Querier, string) (string, error)
	SetAccount(context.Context, db.Querier, string, string) error
	LockOwners(context.Context, db.Querier, string) ([]Membership, error)
	GetMembership(context.Context, db.Querier, string, string) (Membership, error)
	CreateMembership(context.Context, db.Querier, Membership) (Membership, error)
	UpdateMembershipRole(context.Context, db.Querier, string, string, identity.Role) (Membership, error)
	UpdateMembershipStatus(context.Context, db.Querier, string, string, bool) (Membership, error)
	GetOrganization(context.Context, db.Querier, string) (Organization, error)
	AppendAudit(context.Context, db.Querier, AuditRecord) error
}

type Service struct {
	repo         *Repository
	accounts     AccountAccess
	authorizer   Authorizer
	queries      db.Querier
	transactions TransactionRunner
	clk          clock.Clock
}

func NewService(repo *Repository, accounts AccountAccess, authorizer Authorizer, queries db.Querier, transactions TransactionRunner, clk clock.Clock) (*Service, error) {
	if repo == nil || accounts == nil || authorizer == nil || queries == nil || transactions == nil || clk == nil {
		return nil, fmt.Errorf("invites: service dependencies are required")
	}
	return &Service{repo: repo, accounts: accounts, authorizer: authorizer, queries: queries, transactions: transactions, clk: clk}, nil
}

func (s *Service) event(ctx context.Context, principal identity.Principal, orgID, action, targetType, targetID, reason string, metadata AuditMetadata) AuditRecord {
	return AuditRecord{
		OrgID: orgID, ActorID: principal.UserID, Action: action,
		TargetType: targetType, TargetID: targetID, Reason: reason,
		RequestID: observability.RequestIDFrom(ctx), CorrelationID: observability.CorrelationIDFrom(ctx),
		Metadata: metadata, CreatedAt: s.clk.Now(),
	}
}
