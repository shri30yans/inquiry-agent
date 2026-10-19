package agents

import "github.com/zyphrlabs/inquiry-agent/internal/runtime"

// Candidate is one inbound message eligible for a reviewable reply draft.
// Message is one chronological turn in the conversation.
type Message struct {
	ConversationID string `json:"conversation_id,omitempty"`
	Channel        string `json:"channel,omitempty"`
	SentAt         string `json:"sent_at,omitempty"`
	ID             string `json:"message_id"`
	Role           string `json:"role"`
	Content        string `json:"content"`
}

// HistorySnapshot contains the eligible history messages retained for context
// selection and the total number eligible before retrieval safeguards.
type HistorySnapshot struct {
	RelatedMessages int
	Messages        []Message
	TotalMessages   int
}

// HistoryContext tells the generator whether the supplied conversation is
// complete. Older messages are selected for relevance and recency when the
// configured input budget cannot hold the whole conversation.
type HistoryContext struct {
	RelatedMessages    int    `json:"related_messages,omitempty"`
	TotalMessages      int    `json:"total_messages"`
	RetrievedMessages  int    `json:"retrieved_messages"`
	IncludedMessages   int    `json:"included_messages"`
	OmittedMessages    int    `json:"omitted_messages"`
	RetrievalTruncated bool   `json:"retrieval_truncated"`
	Truncated          bool   `json:"truncated"`
	Selection          string `json:"selection"`
}

// Suggestion is the model's structured draft response. The customer-visible
// text is derived from Segments, so there is one source of truth for it.
type Suggestion struct {
	ReplyIntent  string                `json:"reply_intent"`
	Segments     []Segment             `json:"segments"`
	Category     string                `json:"category"`
	Confidence   float64               `json:"confidence"`
	Rationale    string                `json:"rationale"`
	Unanswered   []string              `json:"unanswered_questions"`
	ToolEvidence []runtime.ToolOutcome `json:"tool_evidence,omitempty"`
	// Unparsed holds the model's raw text when it was not a valid structured
	// reply. It is shown to a person and never sent.
	Unparsed string `json:"-"`
}

// Reply is the text the customer would read.
func (s Suggestion) Reply() string { return Render(s.Segments) }

// AutomaticReply is a saved assistant response ready for the outbound worker.
// Its request id is persisted before provider dispatch so retries cannot send
// a different model response under a new identity.
type AutomaticReply struct {
	DraftID         string
	OrgID           string
	ConversationID  string
	SourceMessageID string
	RequestID       string
	Channel         string
	Intent          string
	Body            string
}

// GenerationInput contains only the context needed to draft a reply. These
// fields are serialized as data, separate from the model's fixed policy prompt.
type GenerationInput struct {
	Channel        string                  `json:"channel"`
	Subject        string                  `json:"subject"`
	AgentGuidance  string                  `json:"agent_guidance"`
	SafetyRules    string                  `json:"agent_safety_rules"`
	HandoffMessage string                  `json:"configured_handoff_message"`
	History        []Message               `json:"conversation"`
	HistoryContext HistoryContext          `json:"history_context"`
	Knowledge      []runtime.KnowledgeFact `json:"approved_knowledge"`
}
