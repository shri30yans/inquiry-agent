package agents

import (
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"strings"
	"unicode/utf8"
)

const automaticReplyMaxRunes = 800

func automaticReplyDisposition(item runtime.Candidate, proposal Suggestion, usedKnowledge []runtime.KnowledgeFact) (intent, body, state, requestID string) {
	intent = proposal.ReplyIntent
	if intent != "answer" && intent != "clarification" && intent != "team_followup" {
		intent = "review"
	}
	body = strings.TrimSpace(proposal.Reply)
	if intent == "team_followup" {
		configured := strings.TrimSpace(item.HandoffMessage)
		if configured == "" || utf8.RuneCountInString(configured) > 500 {
			intent = "review"
		} else {
			body = configured
		}
	}
	state = "not_applicable"
	if item.ResponseMode != "safe_auto" {
		return intent, body, state, ""
	}
	state = "skipped"
	short := utf8.RuneCountInString(body) > 0 && utf8.RuneCountInString(body) <= automaticReplyMaxRunes
	eligible := false
	switch intent {
	case "answer":
		eligible = short && hasGroundedAnswer(body, proposal.KnowledgeUsed, usedKnowledge) && hasNoUnanswered(proposal.Unanswered)
	case "clarification":
		eligible = short && asksForOneMissingDetail(body, proposal.Unanswered)
	case "team_followup":
		eligible = body != "" && body == strings.TrimSpace(item.HandoffMessage)
	}
	if eligible {
		state = "queued"
		requestID = ids.New()
	}
	return intent, body, state, requestID
}

func hasRetrievedCitation(citedIDs []string, retrieved []runtime.KnowledgeFact) bool {
	if len(citedIDs) == 0 || len(retrieved) == 0 {
		return false
	}
	allowed := make(map[string]struct{}, len(retrieved))
	for _, fact := range retrieved {
		allowed[fact.ID] = struct{}{}
	}
	for _, id := range citedIDs {
		if _, ok := allowed[id]; ok {
			return true
		}
	}
	return false
}

// hasGroundedAnswer permits unattended answers only when the complete reply is
// quoted from one retrieved, approved fact that the model cited. This strict
// check intentionally sends fewer automatic answers than a model confidence
// score or a merely related citation would; paraphrases remain review drafts.
func hasGroundedAnswer(reply string, citedIDs []string, retrieved []runtime.KnowledgeFact) bool {
	if !hasRetrievedCitation(citedIDs, retrieved) {
		return false
	}
	cited := make(map[string]struct{}, len(citedIDs))
	for _, id := range citedIDs {
		cited[id] = struct{}{}
	}
	normalizedReply := normalizeEvidenceText(reply)
	if normalizedReply == "" {
		return false
	}
	for _, fact := range retrieved {
		if _, ok := cited[fact.ID]; !ok {
			continue
		}
		if normalizeEvidenceText(fact.Body) == normalizedReply {
			return true
		}
	}
	return false
}

func normalizeEvidenceText(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
}

func asksForOneMissingDetail(reply string, unanswered []string) bool {
	var missing string
	for _, detail := range unanswered {
		detail = normalizeEvidenceText(detail)
		if detail == "" {
			continue
		}
		if missing != "" {
			return false
		}
		missing = detail
	}
	// The model identifies a candidate field; it cannot invent the unattended
	// question. Keep this small allowlist auditable. All other requests stay in
	// human review, including credentials and payment details.
	question, allowed := approvedClarifications[missing]
	return allowed && normalizeEvidenceText(reply) == normalizeEvidenceText(question)
}

var approvedClarifications = map[string]string{
	"location":     "Which location do you mean?",
	"order number": "What is your order number?",
}

func hasNoUnanswered(questions []string) bool {
	for _, question := range questions {
		if strings.TrimSpace(question) != "" {
			return false
		}
	}
	return true
}
