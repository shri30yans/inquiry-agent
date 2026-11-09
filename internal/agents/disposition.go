package agents

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// Hold says why a reply was not sent automatically.
type Hold struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// Hold codes that do not come from a Finding.
const (
	HoldModelChoseReview    = "model_requested_review"
	HoldVerifierUnavailable = "verifier_unavailable"
	HoldUnsupportedClaim    = "claim_not_supported"
	HoldHistoryContext      = "history_context"
	HoldInvalidReply        = "invalid_reply"
	HoldHandoffMessage      = "handoff_message_invalid"
)

// Disposition is what happens to a proposed reply. It is a pure function of the
// proposal and the checks, never of the model's confidence.
type Disposition struct {
	Intent    string
	Body      string
	State     string // not_applicable, queued or skipped, as stored on the draft
	RequestID string
	Hold      *Hold
}

type dispositionInput struct {
	ResponseMode string
	Handoff      string
	Proposal     Suggestion
	Findings     []Finding
	Verification *Verification
	// VerifierError is set when claims needed verifying and the verifier failed.
	VerifierError string
	// ReviewReason, when set, forces human review of any reply that is not the
	// fixed handoff, for example because context from other threads was used.
	ReviewReason string
}

// decide turns a proposal and its checks into a disposition. Only the fixed
// handoff message and replies that pass every check are queued for sending.
func decide(in dispositionInput) Disposition {
	intent := in.Proposal.ReplyIntent
	if intent != "answer" && intent != "clarification" && intent != "team_followup" {
		intent = "review"
	}
	body := in.Proposal.Reply()
	var hold *Hold
	if intent == "review" {
		hold = &Hold{HoldModelChoseReview, "the Agent asked for a person to review this reply"}
	}
	if in.Proposal.Unparsed != "" {
		intent, body = "review", in.Proposal.Unparsed
		hold = &Hold{HoldInvalidReply, "the Agent did not return a valid structured reply"}
	}
	if intent == "team_followup" {
		configured := strings.TrimSpace(in.Handoff)
		if configured == "" || utf8.RuneCountInString(configured) > 500 {
			intent, hold = "review", &Hold{HoldHandoffMessage, "the policy has no usable handoff message"}
		} else {
			body = configured
		}
	}
	if in.ReviewReason != "" && intent != "team_followup" {
		intent, hold = "review", &Hold{HoldHistoryContext, in.ReviewReason}
	}
	if in.ResponseMode != "safe_auto" {
		return Disposition{Intent: intent, Body: body, State: "not_applicable", Hold: hold}
	}
	if intent != "team_followup" && hold == nil {
		hold = firstHold(in)
	}
	if hold != nil {
		return Disposition{Intent: intent, Body: body, State: "skipped", Hold: hold}
	}
	return Disposition{Intent: intent, Body: body, State: "queued", RequestID: ids.New()}
}

// firstHold returns the first reason an answer or clarification may not be sent
// on its own, or nil when it passes every check.
func firstHold(in dispositionInput) *Hold {
	if len(in.Findings) > 0 {
		return &Hold{in.Findings[0].Code, in.Findings[0].Detail}
	}
	if in.Proposal.ReplyIntent != "answer" {
		return nil // a clarification asks for what is missing and states no facts to verify
	}
	if !hasNoUnanswered(in.Proposal.Unanswered) {
		return &Hold{FindingUnansweredPresent, "the Agent could not answer every part of the question"}
	}
	if in.VerifierError != "" {
		return &Hold{HoldVerifierUnavailable, in.VerifierError}
	}
	if in.Verification == nil {
		return &Hold{HoldVerifierUnavailable, "the claims were not verified"}
	}
	for _, verdict := range in.Verification.Results {
		switch {
		case !verdict.Supported:
			return &Hold{HoldUnsupportedClaim, fmt.Sprintf("claim %d is not supported by its quote: %s", verdict.Index+1, verdict.Note)}
		case verdict.MakesCommitment:
			return &Hold{FindingCommitment, fmt.Sprintf("claim %d makes a commitment the quote does not: %s", verdict.Index+1, verdict.Note)}
		}
	}
	return nil
}

func hasNoUnanswered(questions []string) bool {
	for _, question := range questions {
		if strings.TrimSpace(question) != "" {
			return false
		}
	}
	return true
}
