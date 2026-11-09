package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/db"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

const maxEarlierTurns = 10

type testRequest struct {
	Channel string `json:"channel"`
	Subject string `json:"subject"`
	Message string `json:"message"`
	// Earlier is the conversation so far, oldest first, so a follow-up can be tested.
	Earlier []testTurn `json:"earlier"`
	// Version is "draft" (the saved draft, the default) or "live" (the published version).
	Version string `json:"version"`
}

type testTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type testSource struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Version int    `json:"version"`
	Body    string `json:"body"`
	Cited   bool   `json:"cited"`
}

type testSegment struct {
	Kind    agents.SegmentKind `json:"kind"`
	Text    string             `json:"text"`
	EntryID string             `json:"entry_id"`
	Quote   string             `json:"quote"`
	// Issues are the checks this segment failed, in words.
	Issues []string `json:"issues"`
}

type testResponse struct {
	Decision   string                `json:"decision"`
	Reason     string                `json:"reason"`
	Intent     string                `json:"intent"`
	Reply      string                `json:"reply"`
	Segments   []testSegment         `json:"segments"`
	Sources    []testSource          `json:"sources"`
	Checks     []agents.Check        `json:"checks"`
	Hold       *agents.Hold          `json:"hold"`
	Tools      []runtime.ToolOutcome `json:"tool_evidence"`
	Rationale  string                `json:"rationale"`
	Unanswered []string              `json:"unanswered_questions"`
	ElapsedMS  int64                 `json:"elapsed_ms"`
	Version    string                `json:"version"`
}

// testAgent runs a customer message through the same pipeline live drafting
// uses and returns everything it did, so a builder sees the real agent.
func (s *Server) testAgent(w http.ResponseWriter, r *http.Request, org, agentID string) {
	if !validAgentID(w, agentID) {
		return
	}
	var in testRequest
	if !decodeRequest(w, r, &in, "invalid test scenario") {
		return
	}
	if s.agentTester == nil {
		writeError(w, 503, "AI testing is unavailable because no model is configured")
		return
	}
	scenario, ok := s.testScenario(w, r, org, agentID, in)
	if !ok {
		return
	}
	outcome, err := s.agentTester.Test(r.Context(), scenario)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, testResponseFrom(outcome, in.Version))
}

func (s *Server) testScenario(w http.ResponseWriter, r *http.Request, org, agentID string, in testRequest) (agents.TestInput, bool) {
	if in.Channel != "" && in.Channel != "website" && in.Channel != "email" && in.Channel != "whatsapp" {
		writeError(w, 400, "channel must be website, email, or whatsapp")
		return agents.TestInput{}, false
	}
	earlier, err := earlierTurns(in.Earlier)
	if err != nil {
		writeError(w, 400, err.Error())
		return agents.TestInput{}, false
	}
	scenario := agents.TestInput{OrgID: org, Channel: in.Channel, Subject: in.Subject, Message: in.Message, Earlier: earlier}
	state, err := s.agentManager.Get(r.Context(), org, agentID)
	if err != nil {
		if db.IsNotFound(err) {
			writeError(w, 404, "agent not found")
		} else {
			s.serverError(w, r, err)
		}
		return agents.TestInput{}, false
	}
	scenario.Guidance, scenario.Safety = state.Instructions, state.SafetyRules
	switch in.Version {
	case "", "draft":
	case "live":
		live, err := s.agentManager.ActiveVersion(r.Context(), org, agentID)
		if err != nil {
			writeError(w, 400, "this agent has no published version to test")
			return agents.TestInput{}, false
		}
		scenario.Guidance, scenario.Safety, scenario.AllowedTools = live.Instructions, live.SafetyRules, live.AllowedTools
	default:
		writeError(w, 400, "version must be draft or live")
		return agents.TestInput{}, false
	}
	if scenario.Handoff, err = s.handlingRepo.HandoffForAgent(r.Context(), org, agentID); err != nil {
		s.serverError(w, r, err)
		return agents.TestInput{}, false
	}
	return scenario, true
}

func earlierTurns(turns []testTurn) ([]agents.Message, error) {
	if len(turns) > maxEarlierTurns {
		return nil, errors.New("a test conversation can include at most 10 earlier messages")
	}
	messages := make([]agents.Message, 0, len(turns))
	for _, turn := range turns {
		content := strings.TrimSpace(turn.Content)
		if (turn.Role != "user" && turn.Role != "assistant") || content == "" || utf8.RuneCountInString(content) > 4000 {
			return nil, errors.New("each earlier message needs a role of user or assistant and 1 to 4000 characters")
		}
		messages = append(messages, agents.Message{Role: turn.Role, Content: content})
	}
	return messages, nil
}
