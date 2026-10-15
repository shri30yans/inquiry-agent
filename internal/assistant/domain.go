package assistant

// Candidate is one inbound message eligible for a reviewable reply draft.
type Candidate struct {
	ClaimToken     string
	MessageID      string
	OrgID          string
	ConversationID string
	Channel        string
	Subject        string
	Instructions   string
	ReplyMode      string
	HandoffMessage string
	MessageText    string
}

// KnowledgeFact is a published workspace fact available to the generator.
type KnowledgeFact struct {
	ID          string  `json:"id"`
	Version     int     `json:"version"`
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Body        string  `json:"body"`
	SourceLabel string  `json:"source_label"`
	SourceURL   string  `json:"source_url"`
	Score       float64 `json:"score,omitempty"`
}

// Message is one chronological turn in the conversation.
type Message struct {
	ID      string `json:"message_id"`
	Role    string `json:"role"`
	Content string `json:"content"`
}

// HistorySnapshot contains the eligible history messages retained for context
// selection and the total number eligible before retrieval safeguards.
type HistorySnapshot struct {
	Messages      []Message
	TotalMessages int
}

// HistoryContext tells the generator whether the supplied conversation is
// complete. Older messages are selected for relevance and recency when the
// configured input budget cannot hold the whole conversation.
type HistoryContext struct {
	TotalMessages      int    `json:"total_messages"`
	RetrievedMessages  int    `json:"retrieved_messages"`
	IncludedMessages   int    `json:"included_messages"`
	OmittedMessages    int    `json:"omitted_messages"`
	RetrievalTruncated bool   `json:"retrieval_truncated"`
	Truncated          bool   `json:"truncated"`
	Selection          string `json:"selection"`
}

// Suggestion is the model's structured draft response.
type Suggestion struct {
	Reply         string   `json:"reply"`
	ReplyIntent   string   `json:"reply_intent"`
	Category      string   `json:"category"`
	Confidence    float64  `json:"confidence"`
	Rationale     string   `json:"rationale"`
	Unanswered    []string `json:"unanswered_questions"`
	KnowledgeUsed []string `json:"knowledge_item_ids"`
}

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
	Channel        string          `json:"channel"`
	Subject        string          `json:"subject"`
	Instructions   string          `json:"organization_guidance"`
	HandoffMessage string          `json:"configured_handoff_message"`
	History        []Message       `json:"conversation"`
	HistoryContext HistoryContext  `json:"history_context"`
	Knowledge      []KnowledgeFact `json:"approved_knowledge"`
}
