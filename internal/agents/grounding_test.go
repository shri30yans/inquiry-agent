package agents

import (
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

var (
	hoursEntry   = runtime.KnowledgeFact{ID: "hours", Title: "Opening hours", Body: "We are open Monday to Friday, 9 am to 5 pm."}
	refundEntry  = runtime.KnowledgeFact{ID: "refunds", Title: "Refunds", Body: "Refunds are available within 14 days for unopened products only."}
	testEntries  = map[string]runtime.KnowledgeFact{hoursEntry.ID: hoursEntry, refundEntry.ID: refundEntry}
	hoursQuote   = "We are open Monday to Friday, 9 am to 5 pm."
	refundsQuote = "Refunds are available within 14 days for unopened products only."
)

func fact(text, entry, quote string) Segment {
	return Segment{Kind: SegmentFact, Text: text, EntryID: entry, Quote: quote}
}
func courtesy(text string) Segment { return Segment{Kind: SegmentCourtesy, Text: text} }
func question(text string) Segment { return Segment{Kind: SegmentQuestion, Text: text} }
func codes(findings []Finding) []string {
	out := make([]string, 0, len(findings))
	for _, finding := range findings {
		out = append(out, finding.Code)
	}
	return out
}

func TestCheckReplyAcceptsAFlexibleParaphraseThatQuotesItsSource(t *testing.T) {
	findings := checkReply("answer", []Segment{
		courtesy("Hi Ada, thanks for asking!"),
		fact("Yes, Tuesday at 10 works, since we are open Monday to Friday from 9 am to 5 pm.", "hours", hoursQuote),
	}, testEntries, "Are you open Tuesday at 10?")
	if len(findings) != 0 {
		t.Fatalf("a correct paraphrase was flagged: %+v", findings)
	}
}

func TestCheckReplyFlagsEachWayAReplyCanGoBeyondItsSources(t *testing.T) {
	tests := []struct {
		name     string
		intent   string
		segments []Segment
		customer string
		want     string
	}{
		{"fact cites an entry that was not retrieved", "answer", []Segment{fact("We open at nine.", "invented", hoursQuote)}, "", FindingUnknownEntry},
		{"quote is not in the cited entry", "answer", []Segment{fact("We open at nine.", "hours", "We open every day of the week.")}, "", FindingQuoteNotInEntry},
		{"quote is too short to prove anything", "answer", []Segment{fact("We open at nine.", "hours", "open")}, "", FindingQuoteNotInEntry},
		{"a fact adds a day the quote does not state", "answer", []Segment{fact("We are open Monday to Friday and also Saturday 10 to 2.", "hours", hoursQuote)}, "", FindingNewFact},
		{"a fact changes the number in its quote", "answer", []Segment{fact("Refunds are available within 30 days.", "refunds", refundsQuote)}, "", FindingNewFact},
		{"a fact adds a link", "answer", []Segment{fact("We are open 9 am to 5 pm, see https://example.com/hours.", "hours", hoursQuote)}, "", FindingNewFact},
		{"courtesy carries a number", "answer", []Segment{courtesy("Reply within 2 hours."), fact("We are open 9 am to 5 pm.", "hours", hoursQuote)}, "", FindingNewFact},
		{"courtesy promises something", "answer", []Segment{courtesy("We guarantee a quick fix."), fact("We are open 9 am to 5 pm.", "hours", hoursQuote)}, "", FindingCommitment},
		{"a question asks for a password", "clarification", []Segment{question("What is your password?")}, "", FindingSensitiveRequest},
		{"a question asks for a card number", "clarification", []Segment{question("Which order and card number is it?")}, "", FindingSensitiveRequest},
		{"two questions", "clarification", []Segment{question("Which branch?"), question("Which day?")}, "", FindingQuestionCount},
		{"a clarification without a question", "clarification", []Segment{courtesy("Could you tell me more.")}, "", FindingQuestionCount},
		{"an answer with no fact", "answer", []Segment{courtesy("Happy to help!")}, "", FindingNoFacts},
		{"no segments at all", "answer", nil, "", FindingNoSegments},
		{"an unknown kind", "answer", []Segment{{Kind: "shout", Text: "HELLO"}}, "", FindingBadKind},
		{"an empty segment", "answer", []Segment{courtesy("  "), fact("We are open 9 am to 5 pm.", "hours", hoursQuote)}, "", FindingEmptyText},
		{"a reply longer than the limit", "answer", []Segment{courtesy(strings.Repeat("Thank you. ", 80)), fact("We are open 9 am to 5 pm.", "hours", hoursQuote)}, "", FindingTooLong},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := codes(checkReply(test.intent, test.segments, testEntries, test.customer))
			for _, code := range got {
				if code == test.want {
					return
				}
			}
			t.Fatalf("findings = %v, want %q among them", got, test.want)
		})
	}
}

func TestACustomerMayHaveTheirOwnNumbersAndLinksRepeatedBack(t *testing.T) {
	findings := checkReply("answer", []Segment{fact("Order 4821 qualifies, as refunds are available within 14 days for unopened products only.", "refunds", refundsQuote)},
		testEntries, "Can I return order 4821?")
	if len(findings) != 0 {
		t.Fatalf("a number the customer wrote was flagged: %+v", findings)
	}
}

// Quotes may be partial, so a fact can lose a qualification the entry has. No
// deterministic rule can see that; the claim verifier exists for it. This test
// documents the boundary so nobody mistakes the structural checks for more.
func TestStructuralChecksCannotSeeALostQualification(t *testing.T) {
	findings := checkReply("answer", []Segment{fact("Refunds are available.", "refunds", "Refunds are available within 14 days")}, testEntries, "")
	if len(findings) != 0 {
		t.Fatalf("expected the structural checks to pass a partial claim, got %+v", findings)
	}
}

func TestQuoteMatchingIgnoresCaseSpacingAndTypographicQuotes(t *testing.T) {
	entry := map[string]runtime.KnowledgeFact{"e": {ID: "e", Body: "We don’t ship on  Sundays."}}
	if got := checkReply("answer", []Segment{fact("No Sunday shipping.", "e", "we don't ship on sundays.")}, entry, ""); len(got) != 0 {
		t.Fatalf("findings = %+v", got)
	}
}
