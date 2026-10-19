package handling

import "testing"

func TestKnownAnswersRejectAmbiguousAliases(t *testing.T) {
	err := ValidateKnownAnswers([]KnownAnswer{{Name: "Hours", Phrases: []string{"Opening hours", " opening   HOURS "}, Reply: "9 am"}})
	if err == nil {
		t.Fatal("duplicate normalized phrases must fail")
	}
}

func TestFixedRepliesDoNotRequireModelCredentials(t *testing.T) {
	input := CleanPolicyInput(PolicyInput{Name: "Fixed", ResponseMode: "safe_auto", HandoffMessage: DefaultHandoffMessage, KnownAnswers: []PolicyAnswer{{Name: "Hours", Phrases: []string{"Hours?"}, Reply: "9 am"}}})
	if err := ValidatePolicy(input, false); err != nil {
		t.Fatal(err)
	}
	input.KnownAnswers = nil
	if err := ValidatePolicy(input, false); err == nil {
		t.Fatal("non-human policy needs an answer path")
	}
}
