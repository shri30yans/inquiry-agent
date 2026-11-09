package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

// TestScenario runs the same approved-knowledge retrieval, constrained model
// generation and deterministic disposition checks as live preparation, but
// never persists the scenario or its result.
func (s *Service) TestScenario(ctx context.Context, orgID, channel, message, guidance, safety, handoff string) (Suggestion, []runtime.KnowledgeFact, string, string, error) {
	if strings.TrimSpace(message) == "" || len([]rune(message)) > 4000 {
		return Suggestion{}, nil, "", "", errors.New("agents: scenario message must be between 1 and 4000 characters")
	}
	facts, err := s.repository.Knowledge(ctx, orgID, message)
	if err != nil {
		return Suggestion{}, nil, "", "", err
	}
	if channel == "" {
		channel = "website"
	}
	input := GenerationInput{Channel: channel, AgentGuidance: guidance, SafetyRules: safety, HandoffMessage: handoff, Knowledge: facts,
		History:        []Message{{Role: "user", Content: strings.TrimSpace(message)}},
		HistoryContext: HistoryContext{TotalMessages: 1, RetrievedMessages: 1, IncludedMessages: 1, Selection: "scenario message only"}}
	prompt, err := json.Marshal(input)
	if err != nil {
		return Suggestion{}, nil, "", "", err
	}
	allowedTools := s.registry.Names()
	result, err := s.loop.Run(ctx, runtime.LoopInput{Snapshot: runtime.AgentSnapshot{OrgID: orgID, AgentID: "scenario-draft", Version: 1, AllowedTools: allowedTools}, ActorID: runtime.RuntimeActor, RequestID: "scenario:" + ids.New(), Prompt: string(prompt), HandoffMessage: handoff, InitialKnowledge: facts, Simulated: true})
	if err != nil {
		return Suggestion{}, nil, "", "", fmt.Errorf("agents: run test Agent loop: %w", err)
	}
	var proposal Suggestion
	if err := json.Unmarshal([]byte(result.Reply), &proposal); err != nil {
		return Suggestion{}, nil, "", "", fmt.Errorf("agents: decode test Agent reply: %w", err)
	}
	facts = mergeKnowledge(result.Evidence.Knowledge)
	proposal.ToolEvidence = append([]runtime.ToolOutcome(nil), result.Evidence.Tools...)
	if result.Decision == runtime.DecisionHandoff {
		proposal.Reply = result.Reply
		proposal.ReplyIntent = "team_followup"
	}
	if err := validateSuggestion(proposal, facts); err != nil {
		return Suggestion{}, nil, "", "", err
	}
	proposal.Reply = strings.TrimSpace(proposal.Reply)
	allowed := make(map[string]runtime.KnowledgeFact, len(facts))
	for _, fact := range facts {
		allowed[fact.ID] = fact
	}
	cited := make([]runtime.KnowledgeFact, 0, len(proposal.KnowledgeUsed))
	for _, id := range proposal.KnowledgeUsed {
		fact := allowed[id]
		fact.Score = 0
		cited = append(cited, fact)
	}
	item := runtime.Candidate{ResponseMode: "safe_auto", HandoffMessage: handoff}
	intent, body, state, _ := automaticReplyDisposition(item, proposal, facts)
	decision, reason := "refused-unsafe", "The proposal did not pass the deterministic safety checks, so it should not be sent automatically."
	switch {
	case intent == "team_followup":
		decision, reason, proposal.Reply = "handoff", "The agent requested teammate follow-up; the configured handoff response is used.", body
	case state == "queued" && (intent == "answer" || intent == "clarification"):
		decision, reason = "answer", "The proposal passed the deterministic response checks."
	}
	return proposal, cited, decision, reason, nil
}

func mergeKnowledge(facts []runtime.KnowledgeFact) []runtime.KnowledgeFact {
	out := make([]runtime.KnowledgeFact, 0, len(facts))
	seen := make(map[string]struct{}, len(facts))
	for _, fact := range facts {
		key := fmt.Sprintf("%s:%d", fact.ID, fact.Version)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		fact.Score = 0
		out = append(out, fact)
	}
	return out
}

func validateSuggestion(proposal Suggestion, knowledge []runtime.KnowledgeFact) error {
	if strings.TrimSpace(proposal.Reply) == "" || len(proposal.Reply) > 20000 || !utf8.ValidString(proposal.Reply) {
		return errors.New("agents: model returned an empty, oversized or invalid UTF-8 reply")
	}
	if proposal.Confidence < 0 || proposal.Confidence > 1 {
		return errors.New("agents: model confidence is outside 0..1")
	}
	allowed := make(map[string]struct{}, len(knowledge))
	for _, fact := range knowledge {
		allowed[fact.ID] = struct{}{}
	}
	seen := make(map[string]struct{}, len(proposal.KnowledgeUsed))
	for _, id := range proposal.KnowledgeUsed {
		if _, ok := allowed[id]; !ok {
			return fmt.Errorf("agents: model cited unapproved knowledge item %q", id)
		}
		if _, ok := seen[id]; ok {
			return fmt.Errorf("agents: model cited knowledge item %q more than once", id)
		}
		seen[id] = struct{}{}
	}
	return nil
}
