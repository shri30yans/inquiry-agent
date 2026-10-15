// Package assistant creates reply suggestions from inbound support messages.
// The model has no provider access; only deterministic safe-auto decisions are
// queued for delivery by the inbox sender.
package assistant

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/observability"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
)

// MaxDraftAttempts bounds how often one message is sent to the model. After
// the last failure the message is left for staff without a suggestion.
const MaxDraftAttempts = 3

// Repository owns assistant persistence. Implementations load only eligible
// messages and enforce one saved draft per source message.
type Repository interface {
	Pending(ctx context.Context, limit, maxAttempts int) ([]Candidate, error)
	Claim(ctx context.Context, item Candidate, maxAttempts int) (Candidate, bool, error)
	Knowledge(ctx context.Context, orgID, message string) ([]KnowledgeFact, error)
	History(ctx context.Context, item Candidate) (HistorySnapshot, error)
	SaveDraft(ctx context.Context, item Candidate, suggestion Suggestion, knowledge []KnowledgeFact) (bool, error)
	RecordFailure(ctx context.Context, item Candidate, reason string) error
}

// Generator turns a bounded support context into a structured draft. It has no
// access to persistence, credentials or tools that can send messages.
type Generator interface {
	Generate(ctx context.Context, input GenerationInput) (Suggestion, error)
}

// Service coordinates retrieval, generation and draft persistence.
type Service struct {
	repository     Repository
	generator      Generator
	maxInputTokens int
	log            *observability.Logger
}

// New creates an assistant suggestion service with no outbound sending capability.
func New(repository Repository, generator Generator, maxInputTokens int, log *observability.Logger) (*Service, error) {
	if repository == nil {
		return nil, errors.New("assistant: repository is required")
	}
	if generator == nil {
		return nil, errors.New("assistant: generator is required")
	}
	if maxInputTokens <= 0 {
		return nil, errors.New("assistant: positive model input-token budget is required")
	}
	return &Service{repository: repository, generator: generator, maxInputTokens: maxInputTokens, log: log}, nil
}

// GeneratePending creates at most limit suggestions for channels with replies enabled.
// Persistence and model failures are recorded per source message so a bad
// message does not prevent later messages in the batch from being considered.
func (s *Service) GeneratePending(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		return 0, errors.New("assistant: limit must be positive")
	}
	items, err := s.repository.Pending(ctx, limit, MaxDraftAttempts)
	if err != nil {
		return 0, fmt.Errorf("assistant: find pending messages: %w", err)
	}
	created := 0
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return created, err
		}
		item, claimed, err := s.repository.Claim(ctx, item, MaxDraftAttempts)
		if err != nil {
			return created, fmt.Errorf("assistant: claim generation: %w", err)
		}
		if !claimed {
			continue
		}
		// Claim one candidate immediately before generation, not a whole serial
		// batch. The deadline is strictly shorter than the persisted lease.
		generationCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
		count, err := s.generate(generationCtx, item)
		cancel()
		if err != nil {
			if s.log != nil {
				s.log.Warn("assistant suggestion failed", "conversation_id", item.ConversationID, "error", secrets.Redact(err.Error()))
			}
			if recordErr := s.repository.RecordFailure(ctx, item, classifyFailure(err)); recordErr != nil {
				return created, fmt.Errorf("assistant: record failed generation: %w", recordErr)
			}
			continue
		}
		if count {
			created++
		}
	}
	return created, nil
}

func (s *Service) generate(ctx context.Context, item Candidate) (bool, error) {
	knowledge, err := s.repository.Knowledge(ctx, item.OrgID, item.MessageText)
	if err != nil {
		return false, fmt.Errorf("assistant: retrieve approved knowledge: %w", err)
	}
	history, err := s.repository.History(ctx, item)
	if err != nil {
		return false, fmt.Errorf("assistant: load conversation history: %w", err)
	}
	if len(history.Messages) == 0 {
		return false, errors.New("assistant: no conversation messages")
	}
	input := GenerationInput{
		Channel:        item.Channel,
		Subject:        item.Subject,
		Instructions:   item.Instructions,
		HandoffMessage: item.HandoffMessage,
		Knowledge:      knowledge,
	}
	input, err = selectHistory(history, item.MessageID, input, s.maxInputTokens)
	if err != nil {
		return false, err
	}
	proposal, err := s.generator.Generate(ctx, input)
	if err != nil {
		return false, fmt.Errorf("assistant: generate reply: %w", err)
	}
	if err := validateSuggestion(proposal, knowledge); err != nil {
		return false, err
	}
	if input.HistoryContext.Truncated {
		proposal.ReplyIntent = "review"
		proposal.Rationale = fmt.Sprintf(
			"Human review required: the model received %d of %d eligible conversation messages. Verify omitted earlier context before replying.",
			input.HistoryContext.IncludedMessages, input.HistoryContext.TotalMessages,
		)
	}
	proposal.Reply = strings.TrimSpace(proposal.Reply)
	usedFacts := make([]KnowledgeFact, 0, len(proposal.KnowledgeUsed))
	allowed := make(map[string]KnowledgeFact, len(knowledge))
	for _, fact := range knowledge {
		allowed[fact.ID] = fact
	}
	for _, id := range proposal.KnowledgeUsed {
		fact := allowed[id]
		fact.Score = 0
		usedFacts = append(usedFacts, fact)
	}
	if proposal.Unanswered == nil {
		proposal.Unanswered = []string{}
	}
	created, err := s.repository.SaveDraft(ctx, item, proposal, usedFacts)
	if err != nil {
		return false, fmt.Errorf("assistant: save draft: %w", err)
	}
	return created, nil
}

func validateSuggestion(proposal Suggestion, knowledge []KnowledgeFact) error {
	if strings.TrimSpace(proposal.Reply) == "" || len(proposal.Reply) > 20000 || !utf8.ValidString(proposal.Reply) {
		return errors.New("assistant: model returned an empty, oversized or invalid UTF-8 reply")
	}
	if proposal.Confidence < 0 || proposal.Confidence > 1 {
		return errors.New("assistant: model confidence is outside 0..1")
	}
	allowed := make(map[string]struct{}, len(knowledge))
	for _, fact := range knowledge {
		allowed[fact.ID] = struct{}{}
	}
	seen := make(map[string]struct{}, len(proposal.KnowledgeUsed))
	for _, id := range proposal.KnowledgeUsed {
		if _, ok := allowed[id]; !ok {
			return fmt.Errorf("assistant: model cited unapproved knowledge item %q", id)
		}
		if _, ok := seen[id]; ok {
			return fmt.Errorf("assistant: model cited knowledge item %q more than once", id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

const historySelectionPolicy = "current inbound plus retrieved earlier turns ranked by shared terms, then recency; retrieval checks up to 64 recent and 64 full-text matches, skipping earlier messages over 16 KiB"

type historyGroup struct {
	start     int
	end       int
	relevance int
	order     int
}

// selectHistory keeps the complete current inbound message, then fits earlier
// inquiry turns into the same input budget used by the model client. It never
// clips message text; every omission is described in HistoryContext.
func selectHistory(snapshot HistorySnapshot, currentMessageID string, input GenerationInput, budgetTokens int) (GenerationInput, error) {
	history := snapshot.Messages
	if snapshot.TotalMessages < len(history) {
		return GenerationInput{}, errors.New("assistant: retrieved history count exceeds eligible history count")
	}
	currentIndex := -1
	for i := range history {
		if history[i].ID == currentMessageID && history[i].Role == "user" {
			currentIndex = i
			break
		}
	}
	if currentIndex < 0 {
		return GenerationInput{}, errors.New("assistant: current inbound message is missing from conversation history")
	}

	current := history[currentIndex]
	retrievalOmitted := snapshot.TotalMessages - len(history)
	input.History = []Message{current}
	input.HistoryContext = HistoryContext{
		TotalMessages:      snapshot.TotalMessages,
		RetrievedMessages:  len(history),
		IncludedMessages:   1,
		OmittedMessages:    snapshot.TotalMessages - 1,
		RetrievalTruncated: retrievalOmitted > 0,
		Truncated:          snapshot.TotalMessages > 1,
		Selection:          historySelectionPolicy,
	}
	needed, err := modelInputTokenUpperBound(input)
	if err != nil {
		return GenerationInput{}, fmt.Errorf("assistant: estimate required model context: %w", err)
	}
	if needed > budgetTokens {
		return GenerationInput{}, fmt.Errorf("assistant: required current inbound and fixed context need up to %d input tokens by the conservative UTF-8 byte bound; configured budget is %d", needed, budgetTokens)
	}

	groups := groupEarlierHistory(history[:currentIndex], current.Content)
	selected := make([]bool, len(groups))
	order := make([]int, len(groups))
	for i := range groups {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		left, right := groups[order[i]], groups[order[j]]
		if left.relevance != right.relevance {
			return left.relevance > right.relevance
		}
		return left.order > right.order
	})

	for _, groupIndex := range order {
		selected[groupIndex] = true
		candidate := historyWithSelectedGroups(history[:currentIndex], current, groups, selected)
		input.History = candidate
		input.HistoryContext.IncludedMessages = len(candidate)
		input.HistoryContext.OmittedMessages = snapshot.TotalMessages - len(candidate)
		input.HistoryContext.Truncated = input.HistoryContext.OmittedMessages > 0
		needed, err = modelInputTokenUpperBound(input)
		if err != nil {
			return GenerationInput{}, fmt.Errorf("assistant: estimate selected model context: %w", err)
		}
		if needed > budgetTokens {
			selected[groupIndex] = false
		}
	}

	input.History = historyWithSelectedGroups(history[:currentIndex], current, groups, selected)
	input.HistoryContext.IncludedMessages = len(input.History)
	input.HistoryContext.OmittedMessages = snapshot.TotalMessages - len(input.History)
	input.HistoryContext.Truncated = input.HistoryContext.OmittedMessages > 0
	needed, err = modelInputTokenUpperBound(input)
	if err != nil {
		return GenerationInput{}, fmt.Errorf("assistant: estimate final model context: %w", err)
	}
	if needed > budgetTokens {
		return GenerationInput{}, fmt.Errorf("assistant: selected model context needs up to %d input tokens by the conservative UTF-8 byte bound; configured budget is %d", needed, budgetTokens)
	}
	return input, nil
}

func groupEarlierHistory(history []Message, currentContent string) []historyGroup {
	groups := make([]historyGroup, 0, len(history))
	start := -1
	flush := func(end int) {
		if start < 0 || end <= start {
			return
		}
		group := historyGroup{start: start, end: end, order: start}
		var text strings.Builder
		for i := start; i < end; i++ {
			if history[i].Role == "user" {
				text.WriteString(history[i].Content)
				text.WriteByte(' ')
			}
		}
		group.relevance = sharedTermCount(currentContent, text.String())
		groups = append(groups, group)
	}
	for i, message := range history {
		if message.Role == "user" {
			flush(i)
			start = i
		} else if start < 0 {
			start = i
		}
	}
	flush(len(history))
	return groups
}

func historyWithSelectedGroups(history []Message, current Message, groups []historyGroup, selected []bool) []Message {
	out := make([]Message, 0, len(history)+1)
	selectedGroups := make(map[int]historyGroup, len(groups))
	for groupIndex, group := range groups {
		if selected[groupIndex] {
			selectedGroups[group.start] = group
		}
	}
	for i := 0; i < len(history); {
		if group, ok := selectedGroups[i]; ok {
			out = append(out, history[group.start:group.end]...)
			i = group.end
			continue
		}
		i++
	}
	out = append(out, current)
	return out
}

func sharedTermCount(current, earlier string) int {
	currentTerms := historyTerms(current)
	earlierTerms := historyTerms(earlier)
	count := 0
	for term := range earlierTerms {
		if _, ok := currentTerms[term]; ok {
			count++
		}
	}
	return count
}

func historyTerms(text string) map[string]struct{} {
	terms := make(map[string]struct{})
	for _, term := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}) {
		if utf8.RuneCountInString(term) >= 3 {
			terms[term] = struct{}{}
		}
	}
	return terms
}

func classifyFailure(err error) string {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "the model request timed out or was canceled"
	}
	return "the model returned an error or an invalid suggestion"
}
