// Package agentstest builds scripted model replies and a stand-in claim
// verifier for integration tests, so every test writes replies in the current
// segment format the same way. It is test support only and owns no behaviour.
package agentstest

import (
	"context"
	"encoding/json"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
)

// Courtesy is a greeting or thanks segment.
func Courtesy(text string) agents.Segment {
	return agents.Segment{Kind: agents.SegmentCourtesy, Text: text}
}

// Fact is a statement of fact quoting the knowledge entry it comes from.
func Fact(text, entryID, quote string) agents.Segment {
	return agents.Segment{Kind: agents.SegmentFact, Text: text, EntryID: entryID, Quote: quote}
}

// Question asks the customer one thing.
func Question(text string) agents.Segment {
	return agents.Segment{Kind: agents.SegmentQuestion, Text: text}
}

// Reply is the JSON a model returns for the given intent and segments.
func Reply(intent string, segments ...agents.Segment) string {
	if segments == nil {
		segments = []agents.Segment{}
	}
	body, err := json.Marshal(agents.Suggestion{ReplyIntent: intent, Segments: segments, Category: "support", Confidence: 0.9, Rationale: "scripted test reply", Unanswered: []string{}})
	if err != nil {
		panic(err) // a marshalling failure here is a bug in this helper
	}
	return string(body)
}

// Handoff is the reply of an Agent that passes the message to the team.
func Handoff() string { return Reply("team_followup") }

// ApprovingVerifier judges every claim supported and promise-free, for tests
// that exercise the pipeline around the verifier rather than the verifier.
type ApprovingVerifier struct{}

// Verify approves every claim.
func (ApprovingVerifier) Verify(_ context.Context, _ string, claims []agents.VerifyClaim) (agents.Verification, error) {
	verdicts := make([]agents.ClaimVerdict, 0, len(claims))
	for _, claim := range claims {
		verdicts = append(verdicts, agents.ClaimVerdict{Index: claim.Index, Supported: true})
	}
	return agents.Verification{Results: verdicts}, nil
}
