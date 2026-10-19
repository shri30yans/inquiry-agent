package agents

import "strings"

// SegmentKind says what a piece of a reply is, so code can hold each kind to its
// own rule instead of guessing which sentences are factual claims.
type SegmentKind string

const (
	// SegmentCourtesy is a greeting, thanks or sign-off. It carries no information.
	SegmentCourtesy SegmentKind = "courtesy"
	// SegmentFact is a statement of fact. It must cite an approved knowledge
	// entry and quote the words that support it.
	SegmentFact SegmentKind = "fact"
	// SegmentQuestion is a question put to the customer.
	SegmentQuestion SegmentKind = "question"
)

// Segment is one ordered piece of a reply. EntryID and Quote are set for facts
// and empty otherwise.
type Segment struct {
	Kind    SegmentKind `json:"kind"`
	Text    string      `json:"text"`
	EntryID string      `json:"entry_id"`
	Quote   string      `json:"quote"`
}

// Render joins segments into the text the customer reads. A segment that starts
// with a line break keeps it; every other join is a single space.
func Render(segments []Segment) string {
	var out strings.Builder
	for i, segment := range segments {
		text := strings.TrimRight(segment.Text, " \t")
		if i > 0 && !strings.HasPrefix(text, "\n") {
			out.WriteByte(' ')
		}
		out.WriteString(text)
	}
	return strings.TrimSpace(out.String())
}

// CitedEntryIDs returns the knowledge entries the fact segments rely on, once
// each and in order of first use.
func CitedEntryIDs(segments []Segment) []string {
	var ids []string
	seen := map[string]bool{}
	for _, segment := range segments {
		if segment.Kind == SegmentFact && segment.EntryID != "" && !seen[segment.EntryID] {
			seen[segment.EntryID] = true
			ids = append(ids, segment.EntryID)
		}
	}
	return ids
}
