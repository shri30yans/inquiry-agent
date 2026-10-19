package httpapi

import "github.com/zyphrlabs/inquiry-agent/internal/agents"

func testResponseFrom(outcome agents.Outcome, version string) testResponse {
	if version == "" {
		version = "draft"
	}
	response := testResponse{
		Decision: outcome.Decision(), Intent: outcome.Disposition.Intent, Reply: outcome.Disposition.Body,
		Segments: testSegments(outcome), Sources: testSources(outcome), Checks: nonEmpty(outcome.Checks), Hold: outcome.Disposition.Hold,
		Tools: nonEmpty(outcome.Proposal.ToolEvidence), Rationale: outcome.Proposal.Rationale, Unanswered: nonEmpty(outcome.Proposal.Unanswered),
		ElapsedMS: outcome.Elapsed.Milliseconds(), Version: version,
	}
	response.Reason = testReason(outcome)
	return response
}

// testReason explains the decision in one sentence a builder can act on.
func testReason(outcome agents.Outcome) string {
	switch outcome.Decision() {
	case "send":
		return "Every check passed, so this reply would be sent without a person."
	case "handoff":
		return "The Agent passed this to your team. The policy's handoff message would be sent and the conversation escalated."
	default:
		if hold := outcome.Disposition.Hold; hold != nil {
			return "A person would review this first: " + hold.Detail + "."
		}
		return "A person would review this first."
	}
}

func testSegments(outcome agents.Outcome) []testSegment {
	segments := make([]testSegment, 0, len(outcome.Proposal.Segments))
	for i, segment := range outcome.Proposal.Segments {
		item := testSegment{Kind: segment.Kind, Text: segment.Text, EntryID: segment.EntryID, Quote: segment.Quote, Issues: []string{}}
		for _, finding := range outcome.Findings {
			if finding.Segment == i {
				item.Issues = append(item.Issues, finding.Detail)
			}
		}
		if outcome.Verification != nil {
			for _, verdict := range outcome.Verification.Results {
				if verdict.Index == i && (!verdict.Supported || verdict.MakesCommitment) {
					item.Issues = append(item.Issues, verdict.Note)
				}
			}
		}
		segments = append(segments, item)
	}
	return segments
}

func testSources(outcome agents.Outcome) []testSource {
	cited := map[string]bool{}
	for _, id := range agents.CitedEntryIDs(outcome.Proposal.Segments) {
		cited[id] = true
	}
	sources := make([]testSource, 0, len(outcome.Retrieved))
	for _, fact := range outcome.Retrieved {
		sources = append(sources, testSource{ID: fact.ID, Title: fact.Title, Version: fact.Version, Body: fact.Body, Cited: cited[fact.ID]})
	}
	return sources
}

func nonEmpty[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
