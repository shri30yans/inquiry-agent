package handling

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

const DefaultHandoffMessage = "I’m checking with our team and will get back to you."

type PolicyAnswer struct {
	Name    string   `json:"name"`
	Phrases []string `json:"phrases"`
	Reply   string   `json:"reply"`
}

type Policy struct {
	Revision          int64          `json:"revision"`
	EscalationRuleIDs []string       `json:"escalation_rule_ids"`
	KnownAnswers      []PolicyAnswer `json:"known_answers"`
	IsSystemDefault   bool           `json:"is_system_default"`
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	ResponseMode      string         `json:"response_mode"`
	HandoffMessage    string         `json:"handoff_message"`
	AgentID           *string        `json:"agent_id"`
	AgentName         *string        `json:"agent_name"`
}

type PolicyInput struct {
	ExpectedRevision  int64          `json:"expected_revision"`
	EscalationRuleIDs []string       `json:"escalation_rule_ids"`
	KnownAnswers      []PolicyAnswer `json:"known_answers"`
	Name              string         `json:"name"`
	ResponseMode      string         `json:"response_mode"`
	HandoffMessage    string         `json:"handoff_message"`
	AgentID           *string        `json:"agent_id"`
}

func CleanPolicyInput(in PolicyInput) PolicyInput {
	in.Name = strings.TrimSpace(in.Name)
	in.ResponseMode = strings.TrimSpace(in.ResponseMode)
	in.HandoffMessage = strings.TrimSpace(in.HandoffMessage)
	if in.HandoffMessage == "" {
		in.HandoffMessage = DefaultHandoffMessage
	}
	if in.AgentID != nil {
		value := strings.TrimSpace(*in.AgentID)
		if value == "" {
			in.AgentID = nil
		} else {
			in.AgentID = &value
		}
	}
	return in
}

func ValidatePolicy(in PolicyInput, configured bool) error {
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 120 {
		return errors.New("handling policy name must be between 1 and 120 characters")
	}
	if in.ResponseMode != "human" && in.ResponseMode != "draft_only" && in.ResponseMode != "safe_auto" {
		return errors.New("response mode must be human, draft_only, or safe_auto")
	}
	if n := utf8.RuneCountInString(in.HandoffMessage); n < 1 || n > 500 {
		return errors.New("handoff message must be between 1 and 500 characters")
	}
	if len(in.EscalationRuleIDs) > 100 {
		return errors.New("a policy supports up to 100 escalation rules")
	}
	seen := map[string]bool{}
	for _, id := range in.EscalationRuleIDs {
		if ids.Validate(id) != nil || seen[id] {
			return errors.New("choose distinct valid escalation rules")
		}
		seen[id] = true
	}
	answers := make([]KnownAnswer, len(in.KnownAnswers))
	for i, answer := range in.KnownAnswers {
		answers[i] = KnownAnswer{Name: answer.Name, Phrases: answer.Phrases, Reply: answer.Reply}
	}
	if err := ValidateKnownAnswers(answers); err != nil {
		return err
	}
	if in.ResponseMode != "human" && in.AgentID == nil && len(in.KnownAnswers) == 0 {
		return errors.New("add a known answer or choose an AI agent before enabling replies")
	}
	if in.ResponseMode != "human" && in.AgentID != nil && !configured {
		return errors.New("configure OPENAI_API_KEY before enabling AI responses")
	}
	if in.AgentID != nil && ids.Validate(*in.AgentID) != nil {
		return errors.New("invalid agent id")
	}
	return nil
}
