package presence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

const HeartbeatWindow = 2 * time.Minute

type Status string

const (
	Available Status = "available"
	Away      Status = "away"
)

func (s Status) Valid() bool { return s == Available || s == Away }

var ErrInvalidStatus = errors.New("presence: status must be available or away")

type Member struct {
	UserID      string     `json:"user_id"`
	DisplayName string     `json:"display_name"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	Status      Status     `json:"status"`
	Available   bool       `json:"available"`
	LastSeenAt  *time.Time `json:"last_seen_at"`
}

type Repository interface {
	Heartbeat(context.Context, string, string) error
	SetStatus(context.Context, string, string, Status) error
	AnyAvailable(context.Context, string) (bool, error)
	List(context.Context, string) ([]Member, error)
}

type Service struct{ repo Repository }

func NewService(repo Repository) (*Service, error) {
	if repo == nil {
		return nil, errors.New("presence: repository is required")
	}
	return &Service{repo: repo}, nil
}

func (s *Service) Heartbeat(ctx context.Context, org, user string) error {
	if err := s.repo.Heartbeat(ctx, org, user); err != nil {
		return fmt.Errorf("presence: record heartbeat: %w", err)
	}
	return nil
}

func (s *Service) SetStatus(ctx context.Context, org, user string, status Status) error {
	if !status.Valid() {
		return ErrInvalidStatus
	}
	if err := s.repo.SetStatus(ctx, org, user, status); err != nil {
		return fmt.Errorf("presence: set status: %w", err)
	}
	return nil
}

func (s *Service) AnyAvailable(ctx context.Context, org string) (bool, error) {
	available, err := s.repo.AnyAvailable(ctx, org)
	if err != nil {
		return false, fmt.Errorf("presence: check availability: %w", err)
	}
	return available, nil
}

func (s *Service) List(ctx context.Context, org string) ([]Member, error) {
	members, err := s.repo.List(ctx, org)
	if err != nil {
		return nil, fmt.Errorf("presence: list team presence: %w", err)
	}
	return members, nil
}

type PostgresRepository struct{ q db.Querier }

func NewPostgresRepository(q db.Querier) (*PostgresRepository, error) {
	if q == nil {
		return nil, errors.New("presence: database is required")
	}
	return &PostgresRepository{q: q}, nil
}
