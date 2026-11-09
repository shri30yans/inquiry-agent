package agents

import (
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"strings"
	"testing"
)

func TestAutomaticReplyDispositionRequiresDeterministicEvidence(t *testing.T) {
	candidate := runtime.Candidate{ResponseMode: "safe_auto", HandoffMessage: "Our team will follow up."}
	fact := []runtime.KnowledgeFact{{ID: "published-fact", Body: "Our hours are 9 to 5."}}
	tests := []struct {
		name     string
		proposal Suggestion
		facts    []runtime.KnowledgeFact
		want     string
		state    string
	}{
		{
			name:     "exact answer from cited knowledge does not need model confidence",
			proposal: Suggestion{ReplyIntent: "answer", Reply: "Our hours are 9 to 5.", Confidence: 0, KnowledgeUsed: []string{"published-fact"}},
			facts:    fact,
			want:     "answer",
			state:    "queued",
		},
		{
			name:     "answer without cited facts stays review only",
			proposal: Suggestion{ReplyIntent: "answer", Reply: "Our hours are 9 to 5.", Confidence: 1},
			facts:    fact,
			want:     "answer",
			state:    "skipped",
		},
		{
			name:     "answer cannot cite a fact outside retrieved context",
			proposal: Suggestion{ReplyIntent: "answer", Reply: "Our hours are 9 to 5.", KnowledgeUsed: []string{"other-fact"}},
			facts:    fact,
			want:     "answer",
			state:    "skipped",
		},
		{
			name:     "answer with unanswered details stays review only",
			proposal: Suggestion{ReplyIntent: "answer", Reply: "Our hours are 9 to 5.", Unanswered: []string{"Which location?"}, KnowledgeUsed: []string{"published-fact"}},
			facts:    fact,
			want:     "answer",
			state:    "skipped",
		},
		{
			name:     "answer over the length bound stays review only",
			proposal: Suggestion{ReplyIntent: "answer", Reply: strings.Repeat("a", automaticReplyMaxRunes+1), KnowledgeUsed: []string{"published-fact"}},
			facts:    fact,
			want:     "answer",
			state:    "skipped",
		},
		{
			name:     "clarification must ask about one identified missing detail",
			proposal: Suggestion{ReplyIntent: "clarification", Reply: "Which location do you mean?", Unanswered: []string{"location"}},
			want:     "clarification",
			state:    "queued",
		},
		{
			name:     "clarification without a question stays review only",
			proposal: Suggestion{ReplyIntent: "clarification", Reply: "Please provide the location.", Unanswered: []string{"location"}},
			want:     "clarification",
			state:    "skipped",
		},
		{
			name:     "clarification without missing information stays review only",
			proposal: Suggestion{ReplyIntent: "clarification", Reply: "Could you clarify?"},
			want:     "clarification",
			state:    "skipped",
		},
		{
			name:     "clarification unrelated to missing detail stays review only",
			proposal: Suggestion{ReplyIntent: "clarification", Reply: "Could you clarify your request?", Unanswered: []string{"location"}},
			want:     "clarification",
			state:    "skipped",
		},
		{
			name:     "answer with one citation and unsupported extra claim stays review only",
			proposal: Suggestion{ReplyIntent: "answer", Reply: "Our hours are 9 to 5 and parking is free.", KnowledgeUsed: []string{"published-fact"}},
			want:     "answer",
			state:    "skipped",
		},
		{
			name:     "handoff uses configured text",
			proposal: Suggestion{ReplyIntent: "team_followup", Reply: "Invented promise", Confidence: 1},
			want:     "team_followup",
			state:    "queued",
		},
		{
			name:     "unknown action fails closed",
			proposal: Suggestion{ReplyIntent: "send_anyway", Reply: "Answer"},
			want:     "review",
			state:    "skipped",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			intent, body, state, requestID := automaticReplyDisposition(candidate, test.proposal, test.facts)
			if intent != test.want || state != test.state {
				t.Fatalf("disposition = intent:%q state:%q body:%q, want intent:%q state:%q", intent, state, body, test.want, test.state)
			}
			if (state == "queued") != (requestID != "") {
				t.Errorf("request id = %q for state %q; want a UUID only for queued replies", requestID, state)
			}
			if test.proposal.ReplyIntent == "team_followup" && body != candidate.HandoffMessage {
				t.Errorf("handoff body = %q, want configured text %q", body, candidate.HandoffMessage)
			}
		})
	}
}

func TestAutomaticReplyDispositionDoesNotQueueDraftOnly(t *testing.T) {
	item := runtime.Candidate{ResponseMode: "draft_only", HandoffMessage: "Our team will follow up."}
	intent, _, state, requestID := automaticReplyDisposition(item,
		Suggestion{ReplyIntent: "answer", Reply: "We open at nine.", Confidence: 1},
		[]runtime.KnowledgeFact{{ID: "published-fact", Body: "We open at nine."}})
	if intent != "answer" || state != "not_applicable" || requestID != "" {
		t.Fatalf("draft-only disposition = intent:%q state:%q request:%q", intent, state, requestID)
	}
}
