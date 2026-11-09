// Package agents creates reply suggestions from inbound support messages.
// The model has no provider access; only deterministic safe-auto decisions are
// queued for delivery by the inbox sender.
package agents

import (
	"context"
	"errors"
	"fmt"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

// MaxDraftAttempts bounds how often one message is sent to the model. After
// the last failure the message is left for staff without a suggestion.
const MaxDraftAttempts = 3

// Repository owns assistant persistence. Implementations load only eligible
// messages and enforce one saved draft per source message.
type Repository interface {
	Pending(ctx context.Context, limit, maxAttempts int) ([]runtime.Candidate, error)
	Claim(ctx context.Context, item runtime.Candidate, maxAttempts int) (runtime.Candidate, bool, error)
	ReleaseClaim(ctx context.Context, item runtime.Candidate) error
	Knowledge(ctx context.Context, orgID, message string) ([]runtime.KnowledgeFact, error)
	History(ctx context.Context, item runtime.Candidate) (HistorySnapshot, error)
	SaveDraft(ctx context.Context, item runtime.Candidate, outcome Outcome) (bool, error)
	RecordFailure(ctx context.Context, item runtime.Candidate, reason string) error
	CandidateCurrent(ctx context.Context, item runtime.Candidate) (bool, error)
}

// Service coordinates retrieval, generation and draft persistence.
type Service struct {
	repository       Repository
	loop             *runtime.Loop
	registry         *runtime.ToolRegistry
	verifier         ClaimVerifier
	verifyTimeout    time.Duration
	maxInputTokens   int
	log              *observability.Logger
	recordUnanswered UnansweredQuestionRecorder
}

type UnansweredQuestionRecorder func(context.Context, string, string, string) error

// New creates an assistant suggestion service with no outbound sending capability.
func New(repository Repository, model runtime.Model, verifier ClaimVerifier, maxInputTokens int, limits runtime.LoopConfig, log *observability.Logger, recorder UnansweredQuestionRecorder, tools ...runtime.Tool) (*Service, error) {
	if repository == nil {
		return nil, errors.New("agents: repository is required")
	}
	if model == nil {
		return nil, errors.New("agents: model is required")
	}
	if verifier == nil {
		return nil, errors.New("agents: claim verifier is required")
	}
	if maxInputTokens <= 0 {
		return nil, errors.New("agents: positive model input-token budget is required")
	}
	if recorder == nil {
		return nil, errors.New("agents: unanswered-question recorder is required")
	}
	registry, err := runtime.NewToolRegistry(tools...)
	if err != nil {
		return nil, err
	}
	loop, err := runtime.NewLoop(model, registry, limits)
	if err != nil {
		return nil, err
	}
	return &Service{repository: repository, loop: loop, registry: registry, verifier: verifier, verifyTimeout: limits.CallTimeout, maxInputTokens: maxInputTokens, log: log, recordUnanswered: recorder}, nil
}

// GeneratePending creates at most limit suggestions for channels with replies enabled.
// Persistence and model failures are recorded per source message so a bad
// message does not prevent later messages in the batch from being considered.
func (s *Service) GeneratePending(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		return 0, errors.New("agents: limit must be positive")
	}
	items, err := s.repository.Pending(ctx, limit, MaxDraftAttempts)
	if err != nil {
		return 0, fmt.Errorf("agents: find pending messages: %w", err)
	}
	created := 0
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return created, err
		}
		item, claimed, err := s.repository.Claim(ctx, item, MaxDraftAttempts)
		if err != nil {
			return created, fmt.Errorf("agents: claim generation: %w", err)
		}
		if !claimed {
			continue
		}
		current, currentErr := s.repository.CandidateCurrent(ctx, item)
		if currentErr != nil {
			return created, fmt.Errorf("agents: verify claimed message before loop: %w", currentErr)
		}
		if !current {
			if err := s.repository.ReleaseClaim(ctx, item); err != nil {
				return created, fmt.Errorf("agents: release stale generation claim: %w", err)
			}
			continue
		}
		// Claim one candidate immediately before generation, not a whole serial
		// batch. The deadline is strictly shorter than the persisted lease.
		generationCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		runCtx, stopRun := context.WithCancel(generationCtx)
		watchDone := make(chan struct{})
		go s.cancelStaleCandidate(runCtx, item, stopRun, watchDone)
		count, err := s.generate(runCtx, item)
		stopRun()
		<-watchDone
		cancel()
		if err != nil {
			stillCurrent, currentErr := s.repository.CandidateCurrent(ctx, item)
			if currentErr != nil {
				return created, fmt.Errorf("agents: verify cancelled generation: %w", currentErr)
			}
			if !stillCurrent {
				if releaseErr := s.repository.ReleaseClaim(ctx, item); releaseErr != nil {
					return created, fmt.Errorf("agents: release cancelled generation claim: %w", releaseErr)
				}
				continue
			}
			if s.log != nil {
				s.log.Warn("assistant suggestion failed", "conversation_id", item.ConversationID, "error", secrets.Redact(err.Error()))
			}
			if recordErr := s.repository.RecordFailure(ctx, item, classifyFailure(err)); recordErr != nil {
				return created, fmt.Errorf("agents: record failed generation: %w", recordErr)
			}
			continue
		}
		if count {
			created++
		}
	}
	return created, nil
}

func (s *Service) generate(ctx context.Context, item runtime.Candidate) (bool, error) {
	knowledge, err := s.repository.Knowledge(ctx, item.OrgID, item.MessageText)
	if err != nil {
		return false, fmt.Errorf("agents: retrieve approved knowledge: %w", err)
	}
	history, err := s.repository.History(ctx, item)
	if err != nil {
		return false, fmt.Errorf("agents: load conversation history: %w", err)
	}
	if len(history.Messages) == 0 {
		return false, errors.New("agents: no conversation messages")
	}
	input := GenerationInput{
		Channel:        item.Channel,
		Subject:        item.Subject,
		AgentGuidance:  item.AgentGuidance,
		SafetyRules:    item.SafetyRules,
		HandoffMessage: item.HandoffMessage,
		Knowledge:      knowledge,
	}
	input, err = selectHistory(history, item.MessageID, input, s.maxInputTokens)
	if err != nil {
		return false, err
	}
	outcome, err := s.Run(ctx, Request{
		OrgID: item.OrgID, AgentID: item.AgentID, AgentVersion: item.AgentVersion, AllowedTools: item.AllowedTools,
		QualificationFields: item.QualificationFields, Candidate: item, ConversationID: item.ConversationID,
		SourceMessageID: item.MessageID, RequestID: "agent:" + item.MessageID, ResponseMode: item.ResponseMode,
		Input: input, ReviewReason: reviewReason(input.HistoryContext),
	})
	if err != nil {
		return false, err
	}
	if s.recordUnanswered != nil {
		for _, question := range outcome.Proposal.Unanswered {
			if err := s.recordUnanswered(ctx, item.OrgID, item.ConversationID, question); err != nil {
				return false, fmt.Errorf("agents: record unanswered question: %w", err)
			}
		}
	}
	created, err := s.repository.SaveDraft(ctx, item, outcome)
	if err != nil {
		return false, fmt.Errorf("agents: save draft: %w", err)
	}
	return created, nil
}

// reviewReason says why a reply must go to a person whatever it contains, or
// returns "" when the model saw the whole, single-customer conversation.
func reviewReason(history HistoryContext) string {
	switch {
	case history.Truncated:
		return fmt.Sprintf("Human review required: the model received %d of %d eligible conversation messages. Verify omitted earlier context before replying.", history.IncludedMessages, history.TotalMessages)
	case history.RelatedMessages > 0:
		return "Human review required: this suggestion uses other conversations linked to the same customer. Verify identity and context before sending."
	}
	return ""
}

func (s *Service) cancelStaleCandidate(ctx context.Context, item runtime.Candidate, cancel context.CancelFunc, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			current, err := s.repository.CandidateCurrent(ctx, item)
			if err != nil || !current {
				cancel()
				return
			}
		}
	}
}

func classifyFailure(err error) string {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "the model request timed out or was canceled"
	}
	return "the model returned an error or an invalid suggestion"
}
