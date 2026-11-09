package agents

import "testing"

func answer(findings ...Finding) dispositionInput {
	return dispositionInput{
		ResponseMode: "safe_auto", Handoff: "A teammate will follow up.", Findings: findings,
		Proposal:     Suggestion{ReplyIntent: "answer", Segments: []Segment{fact("We are open 9 am to 5 pm.", "hours", hoursQuote)}, Unanswered: []string{}},
		Verification: &Verification{Results: []ClaimVerdict{{Index: 0, Supported: true}}},
	}
}

func TestDecideQueuesOnlyWhatPassesEveryCheck(t *testing.T) {
	passing := decide(answer())
	if passing.State != "queued" || passing.RequestID == "" || passing.Hold != nil || passing.Body != "We are open 9 am to 5 pm." {
		t.Fatalf("a passing answer = %+v", passing)
	}
	tests := []struct {
		name   string
		mutate func(*dispositionInput)
		hold   string
	}{
		{"a structural finding", func(in *dispositionInput) { in.Findings = []Finding{{Code: FindingNewFact, Detail: "x"}} }, FindingNewFact},
		{"an unanswered part", func(in *dispositionInput) { in.Proposal.Unanswered = []string{"Which branch?"} }, FindingUnansweredPresent},
		{"a verifier that failed", func(in *dispositionInput) { in.Verification, in.VerifierError = nil, "timeout" }, HoldVerifierUnavailable},
		{"claims that were never verified", func(in *dispositionInput) { in.Verification = nil }, HoldVerifierUnavailable},
		{"a claim the quote does not support", func(in *dispositionInput) { in.Verification.Results[0].Supported = false }, HoldUnsupportedClaim},
		{"a claim that makes a commitment", func(in *dispositionInput) { in.Verification.Results[0].MakesCommitment = true }, FindingCommitment},
		{"a reason to review everything", func(in *dispositionInput) { in.ReviewReason = "other threads were used" }, HoldHistoryContext},
		{"the model asking for review", func(in *dispositionInput) { in.Proposal.ReplyIntent = "review" }, HoldModelChoseReview},
		{"an unknown intent", func(in *dispositionInput) { in.Proposal.ReplyIntent = "send_anyway" }, HoldModelChoseReview},
		{"unparseable model output", func(in *dispositionInput) { in.Proposal = Suggestion{Unparsed: "sure, whatever"} }, HoldInvalidReply},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			in := answer()
			test.mutate(&in)
			got := decide(in)
			if got.State != "skipped" || got.RequestID != "" || got.Hold == nil || got.Hold.Code != test.hold {
				t.Fatalf("disposition = %+v (hold %+v), want skipped with %q", got, got.Hold, test.hold)
			}
		})
	}
}

func TestDecideSendsOnlyTheConfiguredHandoffNotModelText(t *testing.T) {
	in := dispositionInput{ResponseMode: "safe_auto", Handoff: "A teammate will follow up.", Proposal: Suggestion{ReplyIntent: "team_followup", Segments: []Segment{courtesy("I promise a refund today.")}}}
	got := decide(in)
	if got.State != "queued" || got.Body != "A teammate will follow up." {
		t.Fatalf("handoff disposition = %+v", got)
	}
	in.Handoff = "  "
	if got := decide(in); got.Intent != "review" || got.State != "skipped" {
		t.Fatalf("a missing handoff message must fall back to review, got %+v", got)
	}
}

func TestDecideNeverQueuesWhenThePolicyDoesNotSendAutomatically(t *testing.T) {
	in := answer()
	in.ResponseMode = "draft_only"
	got := decide(in)
	if got.State != "not_applicable" || got.RequestID != "" {
		t.Fatalf("draft-only disposition = %+v", got)
	}
}

func TestDecideReviewReasonDoesNotBlockTheFixedHandoff(t *testing.T) {
	in := dispositionInput{ResponseMode: "safe_auto", Handoff: "A teammate will follow up.", Proposal: Suggestion{ReplyIntent: "team_followup"}, ReviewReason: "x"}
	if got := decide(in); got.State != "queued" {
		t.Fatalf("the fixed handoff must still be sent, got %+v", got)
	}
}

func TestAClarificationNeedsNoVerifier(t *testing.T) {
	in := dispositionInput{ResponseMode: "safe_auto", Proposal: Suggestion{ReplyIntent: "clarification", Segments: []Segment{question("Which branch do you mean?")}, Unanswered: []string{"branch"}}}
	got := decide(in)
	if got.State != "queued" {
		t.Fatalf("disposition = %+v", got)
	}
}
