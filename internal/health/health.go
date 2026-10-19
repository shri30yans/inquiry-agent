package health

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
)

const listLimit = 20

type FailedRun struct {
	RunID          string    `json:"run_id"`
	WorkflowID     string    `json:"workflow_id"`
	WorkflowName   string    `json:"workflow_name"`
	ConversationID *string   `json:"conversation_id"`
	Error          string    `json:"error"`
	StartedAt      time.Time `json:"started_at"`
}

type UncertainReply struct {
	MessageID      string    `json:"message_id"`
	ConversationID string    `json:"conversation_id"`
	SentAt         time.Time `json:"sent_at"`
}

type SyncProblem struct {
	AccountID           string     `json:"account_id"`
	Address             string     `json:"address"`
	Status              string     `json:"status"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastAttemptAt       *time.Time `json:"last_attempt_at"`
	Detail              string     `json:"detail"`
}

type Workspace struct {
	FailedAutomationRuns []FailedRun      `json:"failed_automation_runs"`
	UncertainReplies     []UncertainReply `json:"uncertain_replies"`
	MailboxSyncProblems  []SyncProblem    `json:"mailbox_sync_problems"`
	DraftsNotGenerated   int              `json:"drafts_not_generated"`
}

type Repository interface {
	Workspace(context.Context, string, int, int) (Workspace, error)
}

type Service struct{ repository Repository }

func NewService(repository Repository) (*Service, error) {
	if repository == nil {
		return nil, errors.New("health: repository is required")
	}
	return &Service{repository: repository}, nil
}

func (s *Service) Workspace(ctx context.Context, org string) (Workspace, error) {
	result, err := s.repository.Workspace(ctx, org, listLimit, agents.MaxDraftAttempts)
	if err != nil {
		return Workspace{}, fmt.Errorf("health: read workspace readiness: %w", err)
	}
	return result, nil
}

type PostgresRepository struct{ q db.Querier }

func NewPostgresRepository(q db.Querier) (*PostgresRepository, error) {
	if q == nil {
		return nil, errors.New("health: database querier is required")
	}
	return &PostgresRepository{q: q}, nil
}
