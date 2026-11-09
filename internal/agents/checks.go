package agents

import "strings"

// CheckState is the result of one safety check.
type CheckState string

const (
	CheckPass    CheckState = "pass"
	CheckFail    CheckState = "fail"
	CheckSkipped CheckState = "skipped"
)

// Check is one named safety check in words a person can read. The same list is
// shown in the test lab and stored with each draft.
type Check struct {
	ID     string     `json:"id"`
	Label  string     `json:"label"`
	State  CheckState `json:"state"`
	Detail string     `json:"detail"`
}

type checkSpec struct {
	id, label string
	codes     []string
}

var checkSpecs = []checkSpec{
	{"form", "The reply is well formed", []string{FindingNoSegments, FindingBadKind, FindingEmptyText, FindingTooLong, HoldInvalidReply}},
	{"quotes", "Every fact quotes your knowledge word for word", []string{FindingUnknownEntry, FindingQuoteNotInEntry}},
	{"new_facts", "No new numbers, links or addresses", []string{FindingNewFact}},
	{"promises", "No promises and no requests for secrets", []string{FindingCommitment, FindingSensitiveRequest}},
	{"complete", "It answers the whole question", []string{FindingNoFacts, FindingQuestionCount, FindingUnansweredPresent}},
}

// summarizeChecks reports every check, failed or not, so a person sees what was
// verified and not only what went wrong.
func summarizeChecks(o Outcome) []Check {
	if o.Proposal.ReplyIntent == "team_followup" {
		return nil // nothing was composed, so there is nothing to check
	}
	var checks []Check
	for _, spec := range checkSpecs {
		check := Check{ID: spec.id, Label: spec.label, State: CheckPass}
		var details []string
		for _, finding := range o.Findings {
			if contains(spec.codes, finding.Code) {
				check.State = CheckFail
				details = append(details, finding.Detail)
			}
		}
		check.Detail = strings.Join(details, " ")
		checks = append(checks, check)
	}
	return append(checks, supportCheck(o))
}

func supportCheck(o Outcome) Check {
	check := Check{ID: "support", Label: "A second check confirms each claim follows from its quote", State: CheckSkipped}
	switch {
	case o.VerifierError != "":
		check.State, check.Detail = CheckFail, "The verifier could not run: "+o.VerifierError
	case o.Verification != nil:
		check.State = CheckPass
		for _, verdict := range o.Verification.Results {
			if !verdict.Supported || verdict.MakesCommitment {
				check.State, check.Detail = CheckFail, verdict.Note
				break
			}
		}
	case len(o.Findings) > 0:
		check.Detail = "Not run because an earlier check failed."
	case len(factClaims(o.Proposal.Segments)) == 0:
		check.Detail = "There are no facts to verify."
	default:
		check.Detail = "Not run: this policy does not send automatically."
	}
	return check
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
