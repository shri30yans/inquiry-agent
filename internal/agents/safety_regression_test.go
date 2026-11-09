package agents

import (
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

import "testing"

func TestUnattendedClarificationCannotRequestSecretsOrAppendInstructions(t *testing.T) {
	for _, proposal := range []Suggestion{
		{ReplyIntent: "clarification", Reply: "What is your password?", Unanswered: []string{"password"}},
		{ReplyIntent: "clarification", Reply: "What is your OTP?", Unanswered: []string{"OTP"}},
		{ReplyIntent: "clarification", Reply: "Which location and password do you mean?", Unanswered: []string{"location"}},
		{ReplyIntent: "clarification", Reply: "What is your order number and card number?", Unanswered: []string{"order number"}},
	} {
		_, _, state, _ := automaticReplyDisposition(runtime.Candidate{ResponseMode: "safe_auto"}, proposal, nil)
		if state == "queued" {
			t.Fatalf("unsafe clarification queued: %+v", proposal)
		}
	}
}
func TestApprovedFactCannotLoseQualifications(t *testing.T) {
	fact := runtime.KnowledgeFact{ID: "fact", Body: "Refunds are available within 14 days for unopened products only."}
	if hasGroundedAnswer("Refunds are available", []string{"fact"}, []runtime.KnowledgeFact{fact}) {
		t.Fatal("partial fact accepted without its qualifications")
	}
	if !hasGroundedAnswer(fact.Body, []string{"fact"}, []runtime.KnowledgeFact{fact}) {
		t.Fatal("full approved answer rejected")
	}
}
