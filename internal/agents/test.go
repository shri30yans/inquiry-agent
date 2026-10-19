package agents

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// TestInput is a scenario for the test lab. It carries the Agent definition to
// try, so an unsaved or unpublished version can be tested before it goes live.
type TestInput struct {
	OrgID    string
	Channel  string
	Subject  string
	Message  string
	Earlier  []Message // earlier turns of the same conversation, oldest first
	Guidance string
	Safety   string
	Handoff  string
	// AllowedTools are the tools the tested version may use; empty means every
	// tool this deployment provides.
	AllowedTools []string
}

// Test runs the exact pipeline live drafting uses (prompt, tools, checks and
// disposition) against a scenario, with tools simulated and nothing saved. The
// result is evaluated as if the policy sent automatically, so it shows what
// the Agent would do at its most autonomous.
func (s *Service) Test(ctx context.Context, in TestInput) (Outcome, error) {
	message := strings.TrimSpace(in.Message)
	if message == "" || utf8.RuneCountInString(message) > 4000 {
		return Outcome{}, errors.New("agents: scenario message must be between 1 and 4000 characters")
	}
	if in.Channel == "" {
		in.Channel = "website"
	}
	facts, err := s.repository.Knowledge(ctx, in.OrgID, message)
	if err != nil {
		return Outcome{}, err
	}
	tools := in.AllowedTools
	if len(tools) == 0 {
		tools = s.registry.Names()
	}
	history := append(append([]Message(nil), in.Earlier...), Message{Role: "user", Content: message})
	return s.Run(ctx, Request{
		OrgID: in.OrgID, AgentID: "scenario-draft", AgentVersion: 1, AllowedTools: tools,
		RequestID: "scenario:" + ids.New(), ResponseMode: "safe_auto", Simulated: true,
		Input: GenerationInput{
			Channel: in.Channel, Subject: in.Subject, AgentGuidance: in.Guidance, SafetyRules: in.Safety, HandoffMessage: in.Handoff, Knowledge: facts,
			History:        history,
			HistoryContext: HistoryContext{TotalMessages: len(history), RetrievedMessages: len(history), IncludedMessages: len(history), Selection: "scenario conversation"},
		},
	})
}
