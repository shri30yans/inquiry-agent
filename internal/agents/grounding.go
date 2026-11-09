package agents

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

// Finding is one reason a proposed reply cannot be sent without a person. The
// checks here are deterministic; they run before, and independently of, the
// model-based claim verifier.
type Finding struct {
	Code    string `json:"code"`
	Segment int    `json:"segment"` // index into the reply's segments, or -1 for the reply as a whole
	Detail  string `json:"detail"`
}

// Finding codes. They are stored with the draft and shown in the test lab.
const (
	FindingNoSegments        = "no_segments"
	FindingBadKind           = "bad_kind"
	FindingEmptyText         = "empty_text"
	FindingTooLong           = "too_long"
	FindingNoFacts           = "no_facts"
	FindingUnknownEntry      = "unknown_entry"
	FindingQuoteNotInEntry   = "quote_not_in_entry"
	FindingNewFact           = "new_fact"
	FindingCommitment        = "commitment"
	FindingSensitiveRequest  = "sensitive_request"
	FindingQuestionCount     = "question_count"
	FindingUnansweredPresent = "unanswered_questions"
)

const (
	maxReplyRunes    = 800
	maxFactRunes     = 400
	maxCourtesyRunes = 160
	maxQuestionRunes = 200
	minQuoteRunes    = 12
	maxQuestions     = 1
)

var (
	// A digit run, with the separators that belong inside a number or a time.
	numberPattern = regexp.MustCompile(`\d+(?:[.,:]\d+)*`)
	// Links, addresses and handles that must not appear unless already stated.
	contactPattern = regexp.MustCompile(`(?i)https?://\S+|www\.\S+|[a-z0-9._%+-]+@[a-z0-9-]+\.[a-z0-9.-]+`)
	// Words that make a promise or offer money. A courtesy segment may not use
	// them, and a fact segment using them is also checked by the verifier. The list
	// is small on purpose so it stays auditable.
	commitmentPattern = regexp.MustCompile(`(?i)\b(guarantee[ds]?|promise[ds]?|refund(?:s|ed)?|reimburs\w*|compensat\w*|discounts?|free of charge|for free|warranty|definitely will)\b`)
	// A request for secrets or payment details, never acceptable in an automatic reply.
	sensitivePattern = regexp.MustCompile(`(?i)\b(password|passcode|one[- ]time (?:code|password)|otp|pin|cvv|cvc|card number|credit card|debit card|iban|routing number|account number|social security|ssn)\b`)
)

// checkReply applies the structural rules to a proposed reply. entries are the
// approved knowledge entries retrieved for this message; customerText is
// everything the customer has written in this conversation.
func checkReply(intent string, segments []Segment, entries map[string]runtime.KnowledgeFact, customerText string) []Finding {
	if len(segments) == 0 {
		return []Finding{{FindingNoSegments, -1, "the reply has no content"}}
	}
	var findings []Finding
	add := func(code string, index int, format string, args ...any) {
		findings = append(findings, Finding{code, index, fmt.Sprintf(format, args...)})
	}
	if utf8.RuneCountInString(Render(segments)) > maxReplyRunes {
		add(FindingTooLong, -1, "the reply is longer than %d characters", maxReplyRunes)
	}
	var facts, questions int
	for i, segment := range segments {
		text := strings.TrimSpace(segment.Text)
		if text == "" {
			add(FindingEmptyText, i, "the segment is empty")
			continue
		}
		switch segment.Kind {
		case SegmentFact:
			facts++
			findings = append(findings, checkFact(i, segment, entries, customerText)...)
		case SegmentCourtesy:
			findings = append(findings, checkCourtesy(i, text)...)
		case SegmentQuestion:
			questions++
			findings = append(findings, checkQuestion(i, text)...)
		default:
			add(FindingBadKind, i, "unknown segment kind %q", segment.Kind)
		}
	}
	if questions > maxQuestions {
		add(FindingQuestionCount, -1, "an automatic reply may ask at most %d question", maxQuestions)
	}
	switch intent {
	case "answer":
		if facts == 0 {
			add(FindingNoFacts, -1, "an answer must state at least one fact from approved knowledge")
		}
	case "clarification":
		if questions != 1 {
			add(FindingQuestionCount, -1, "a clarification must ask exactly one question")
		}
	}
	return findings
}

func checkFact(index int, segment Segment, entries map[string]runtime.KnowledgeFact, customerText string) []Finding {
	text := strings.TrimSpace(segment.Text)
	var findings []Finding
	if utf8.RuneCountInString(text) > maxFactRunes {
		findings = append(findings, Finding{FindingTooLong, index, fmt.Sprintf("a fact is longer than %d characters", maxFactRunes)})
	}
	entry, ok := entries[segment.EntryID]
	if !ok {
		return append(findings, Finding{FindingUnknownEntry, index, "the cited entry was not retrieved for this message"})
	}
	quote := normalizeEvidence(segment.Quote)
	if utf8.RuneCountInString(quote) < minQuoteRunes || !strings.Contains(normalizeEvidence(entry.Body), quote) {
		return append(findings, Finding{FindingQuoteNotInEntry, index, "the quote is not word for word in the cited entry"})
	}
	for _, token := range newFacts(text, segment.Quote+" "+customerText) {
		findings = append(findings, Finding{FindingNewFact, index, fmt.Sprintf("%q is not in the quote or the customer's message", token)})
	}
	return findings
}

func checkCourtesy(index int, text string) []Finding {
	var findings []Finding
	if utf8.RuneCountInString(text) > maxCourtesyRunes {
		findings = append(findings, Finding{FindingTooLong, index, fmt.Sprintf("a courtesy line is longer than %d characters", maxCourtesyRunes)})
	}
	if numberPattern.MatchString(text) || contactPattern.MatchString(text) {
		findings = append(findings, Finding{FindingNewFact, index, "a courtesy line must not contain numbers, links or addresses"})
	}
	if word := commitmentPattern.FindString(text); word != "" {
		findings = append(findings, Finding{FindingCommitment, index, fmt.Sprintf("%q sounds like a promise", word)})
	}
	return findings
}

func checkQuestion(index int, text string) []Finding {
	var findings []Finding
	if utf8.RuneCountInString(text) > maxQuestionRunes || !strings.HasSuffix(text, "?") {
		findings = append(findings, Finding{FindingTooLong, index, fmt.Sprintf("a question must end with ? and be at most %d characters", maxQuestionRunes)})
	}
	if numberPattern.MatchString(text) || contactPattern.MatchString(text) {
		findings = append(findings, Finding{FindingNewFact, index, "a question must not contain numbers, links or addresses"})
	}
	if word := sensitivePattern.FindString(text); word != "" {
		findings = append(findings, Finding{FindingSensitiveRequest, index, fmt.Sprintf("an automatic reply may not ask for %q", word)})
	}
	if word := commitmentPattern.FindString(text); word != "" {
		findings = append(findings, Finding{FindingCommitment, index, fmt.Sprintf("%q sounds like a promise", word)})
	}
	return findings
}

// newFacts returns the numbers, links and addresses in text that source does
// not contain. A reply may repeat what its quote or the customer said, and
// nothing else of that kind.
func newFacts(text, source string) []string {
	allowedNumbers := map[string]bool{}
	for _, number := range numberPattern.FindAllString(source, -1) {
		allowedNumbers[number] = true
	}
	lowerSource := strings.ToLower(source)
	var unknown []string
	for _, number := range numberPattern.FindAllString(text, -1) {
		if !allowedNumbers[number] {
			unknown = append(unknown, number)
		}
	}
	for _, contact := range contactPattern.FindAllString(text, -1) {
		if !strings.Contains(lowerSource, strings.ToLower(strings.TrimRight(contact, ".,;:)"))) {
			unknown = append(unknown, contact)
		}
	}
	return unknown
}

// normalizeEvidence makes quote matching insensitive to case, spacing and
// typographic quotes, and to nothing else.
func normalizeEvidence(value string) string {
	value = strings.NewReplacer("‘", "'", "’", "'", "“", `"`, "”", `"`, "–", "-", "—", "-").Replace(value)
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}
