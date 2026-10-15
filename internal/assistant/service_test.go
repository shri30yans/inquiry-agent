package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

type repositoryStub struct {
	candidates            []Candidate
	knowledge             []KnowledgeFact
	history               []Message
	historyByConversation map[string][]Message
	historyTotals         map[string]int
	saved                 []Suggestion
	used                  [][]KnowledgeFact
	failures              []string
}

func (r *repositoryStub) Pending(context.Context, int, int) ([]Candidate, error) {
	return r.candidates, nil
}
func (r *repositoryStub) Claim(_ context.Context, item Candidate, _ int) (Candidate, bool, error) {
	return item, true, nil
}
func (r *repositoryStub) Knowledge(context.Context, string, string) ([]KnowledgeFact, error) {
	return r.knowledge, nil
}
func (r *repositoryStub) History(_ context.Context, item Candidate) (HistorySnapshot, error) {
	if history, ok := r.historyByConversation[item.ConversationID]; ok {
		total, ok := r.historyTotals[item.ConversationID]
		if !ok {
			total = len(history)
		}
		return HistorySnapshot{Messages: history, TotalMessages: total}, nil
	}
	return HistorySnapshot{Messages: r.history, TotalMessages: len(r.history)}, nil
}
func (r *repositoryStub) SaveDraft(_ context.Context, _ Candidate, suggestion Suggestion, knowledge []KnowledgeFact) (bool, error) {
	r.saved = append(r.saved, suggestion)
	r.used = append(r.used, knowledge)
	return true, nil
}
func (r *repositoryStub) RecordFailure(_ context.Context, _ Candidate, reason string) error {
	r.failures = append(r.failures, reason)
	return nil
}

type generatorStub struct {
	suggestion Suggestion
	input      GenerationInput
	err        error
}

func (g *generatorStub) Generate(_ context.Context, input GenerationInput) (Suggestion, error) {
	g.input = input
	return g.suggestion, g.err
}

func TestGeneratePendingPersistsValidatedDraftWithCitedKnowledge(t *testing.T) {
	fact := KnowledgeFact{ID: "fact-1", Version: 2, Title: "Opening hours", Body: "Weekdays, 9 to 5"}
	repository := &repositoryStub{
		candidates: []Candidate{{MessageID: "message-1", OrgID: "org-1", ConversationID: "conversation-1", Channel: "email", Subject: "Hours?", Instructions: "Use a warm tone.", HandoffMessage: "Our team will follow up."}},
		knowledge:  []KnowledgeFact{fact},
		history:    []Message{{ID: "message-1", Role: "user", Content: "Are you open today?"}},
	}
	generator := &generatorStub{suggestion: Suggestion{Reply: "  Yes, weekdays from 9 to 5.  ", Confidence: 0.9, KnowledgeUsed: []string{fact.ID}}}
	service, err := New(repository, generator, 10000, nil)
	if err != nil {
		t.Fatal(err)
	}

	created, err := service.GeneratePending(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if created != 1 || len(repository.saved) != 1 {
		t.Fatalf("created=%d saved=%d, want one", created, len(repository.saved))
	}
	if repository.saved[0].Reply != "Yes, weekdays from 9 to 5." {
		t.Errorf("saved reply = %q", repository.saved[0].Reply)
	}
	if len(generator.input.History) != 1 || generator.input.Instructions != "Use a warm tone." || generator.input.HandoffMessage != "Our team will follow up." || len(generator.input.Knowledge) != 1 {
		t.Errorf("generator input = %+v", generator.input)
	}
	if len(repository.used) != 1 || len(repository.used[0]) != 1 || repository.used[0][0].Score != 0 {
		t.Errorf("persisted knowledge context = %+v", repository.used)
	}
}

func TestGeneratePendingRejectsKnowledgeOutsideRetrievedContext(t *testing.T) {
	repository := &repositoryStub{
		candidates: []Candidate{{MessageID: "message-1", OrgID: "org-1", ConversationID: "conversation-1"}},
		history:    []Message{{ID: "message-1", Role: "user", Content: "Question"}},
	}
	generator := &generatorStub{suggestion: Suggestion{Reply: "Answer", KnowledgeUsed: []string{"invented"}}}
	service, err := New(repository, generator, 10000, nil)
	if err != nil {
		t.Fatal(err)
	}

	created, err := service.GeneratePending(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if created != 0 || len(repository.saved) != 0 || len(repository.failures) != 1 {
		t.Fatalf("created=%d saved=%d failures=%v", created, len(repository.saved), repository.failures)
	}
}

func TestGeneratePendingRecordsGeneratorFailureAndContinues(t *testing.T) {
	repository := &repositoryStub{
		candidates: []Candidate{{MessageID: "message-1", ConversationID: "conversation-1"}, {MessageID: "message-2", ConversationID: "conversation-2"}},
		historyByConversation: map[string][]Message{
			"conversation-1": {{ID: "message-1", Role: "user", Content: "Question"}},
			"conversation-2": {{ID: "message-2", Role: "user", Content: "Question"}},
		},
	}
	generator := &sequenceGenerator{results: []generationResult{
		{err: errors.New("provider unavailable")},
		{suggestion: Suggestion{Reply: "Answer", Confidence: 0.5}},
	}}
	service, err := New(repository, generator, 10000, nil)
	if err != nil {
		t.Fatal(err)
	}

	created, err := service.GeneratePending(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if created != 1 || len(repository.failures) != 1 || len(repository.saved) != 1 {
		t.Fatalf("created=%d failures=%d saved=%d", created, len(repository.failures), len(repository.saved))
	}
}

func TestSelectHistoryBudgetsLongConversationAndKeepsRelevantInquiryAndCurrentTurn(t *testing.T) {
	history := make([]Message, 0, 61)
	for i := 0; i < 30; i++ {
		content := fmt.Sprintf("Earlier question %02d asks about a general account detail and should be considered only when it fits. %s", i, strings.Repeat("extra context ", 3))
		if i == 0 {
			content = "I have a question about my invoice and the balance due."
		}
		history = append(history,
			Message{ID: fmt.Sprintf("inbound-%02d", i), Role: "user", Content: content},
			Message{ID: fmt.Sprintf("outbound-%02d", i), Role: "assistant", Content: "Staff response with the prior account context and next steps."},
		)
	}
	current := Message{ID: "current-inbound", Role: "user", Content: "Can you check the invoice for me? 🙂"}
	history = append(history, current)
	input := GenerationInput{
		Channel:        "email",
		Subject:        "Invoice question",
		Instructions:   "Be concise and kind.",
		HandoffMessage: "Our team will follow up.",
		Knowledge:      []KnowledgeFact{{ID: "fact", Title: "Billing", Body: strings.Repeat("Approved billing guidance. ", 30)}},
	}

	selected, err := selectHistory(HistorySnapshot{Messages: history, TotalMessages: len(history)}, current.ID, input, 5000)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected.History) == 0 || selected.History[len(selected.History)-1] != current {
		t.Fatalf("current inbound turn was not retained in full: %+v", selected.History)
	}
	if !utf8.ValidString(selected.History[len(selected.History)-1].Content) {
		t.Fatal("selected current inbound text is invalid UTF-8")
	}
	if selected.HistoryContext.TotalMessages != len(history) || selected.HistoryContext.IncludedMessages != len(selected.History) || selected.HistoryContext.OmittedMessages != len(history)-len(selected.History) || !selected.HistoryContext.Truncated {
		t.Fatalf("history provenance = %+v for %d selected messages", selected.HistoryContext, len(selected.History))
	}
	if selected.HistoryContext.RetrievedMessages != len(history) || selected.HistoryContext.RetrievalTruncated {
		t.Fatalf("complete retrieval provenance = %+v", selected.HistoryContext)
	}
	if selected.HistoryContext.OmittedMessages == 0 || selected.HistoryContext.Selection == "" {
		t.Fatalf("truncation was not described: %+v", selected.HistoryContext)
	}
	if estimated, err := modelInputTokenUpperBound(selected); err != nil || estimated > 5000 {
		t.Fatalf("selected context estimate = %d, err=%v, budget=5000", estimated, err)
	}
	foundRelevantInquiry := false
	for _, message := range selected.History {
		if message.ID == "inbound-00" && strings.Contains(message.Content, "invoice") {
			foundRelevantInquiry = true
		}
		if !utf8.ValidString(message.Content) {
			t.Fatalf("selected message %q is invalid UTF-8", message.ID)
		}
	}
	if !foundRelevantInquiry {
		t.Fatal("older invoice inquiry was not retained despite matching the current turn")
	}
}

func TestSelectHistoryNeverClipsMessagesAndRejectsOversizedCurrentTurn(t *testing.T) {
	current := Message{ID: "current", Role: "user", Content: "Latest question 🙂"}
	old := Message{ID: "older", Role: "user", Content: strings.Repeat("🙂", 5000)}
	input := GenerationInput{Channel: "whatsapp"}
	minimum, err := modelInputTokenUpperBound(GenerationInput{
		Channel:        input.Channel,
		History:        []Message{current},
		HistoryContext: HistoryContext{TotalMessages: 2, RetrievedMessages: 2, IncludedMessages: 1, OmittedMessages: 1, Truncated: true, Selection: historySelectionPolicy},
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := HistorySnapshot{Messages: []Message{old, current}, TotalMessages: 2}
	selected, err := selectHistory(snapshot, current.ID, input, minimum)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected.History) != 1 || selected.History[0] != current || selected.HistoryContext.OmittedMessages != 1 {
		t.Fatalf("oversized prior message was clipped or included: %+v, context=%+v", selected.History, selected.HistoryContext)
	}
	tooLargeCurrent := Message{ID: "current", Role: "user", Content: strings.Repeat("x", minimum)}
	if _, err := selectHistory(HistorySnapshot{Messages: []Message{tooLargeCurrent}, TotalMessages: 1}, tooLargeCurrent.ID, input, minimum); err == nil || !strings.Contains(err.Error(), "required current inbound") {
		t.Fatalf("oversized current turn error = %v", err)
	}
	if _, err := selectHistory(HistorySnapshot{Messages: []Message{current}, TotalMessages: 1}, "missing-current", input, 10000); err == nil || !strings.Contains(err.Error(), "missing from conversation history") {
		t.Fatalf("missing current turn error = %v", err)
	}
}

func TestSelectHistoryBudgetIncludesPolicyAndInputMetadata(t *testing.T) {
	current := Message{ID: "current", Role: "user", Content: "Question"}
	input := GenerationInput{
		Channel:        "email",
		Instructions:   strings.Repeat("Organization guidance. ", 20),
		HandoffMessage: "Escalate to the team.",
		History:        []Message{current},
		HistoryContext: HistoryContext{TotalMessages: 1, RetrievedMessages: 1, IncludedMessages: 1, Selection: historySelectionPolicy},
		Knowledge:      []KnowledgeFact{{ID: "fact", Body: strings.Repeat("Approved fact. ", 30)}},
	}
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	minimum, err := modelInputTokenUpperBound(input)
	if err != nil {
		t.Fatal(err)
	}
	if minimum <= len(data)+100 {
		t.Fatalf("fixture does not distinguish fixed prompt overhead: JSON=%d, complete=%d", len(data), minimum)
	}
	if _, err := selectHistory(HistorySnapshot{Messages: []Message{current}, TotalMessages: 1}, current.ID, input, len(data)+100); err == nil || !strings.Contains(err.Error(), "required current inbound") {
		t.Fatalf("budget excluding fixed policy was accepted: %v", err)
	}
	selected, err := selectHistory(HistorySnapshot{Messages: []Message{current}, TotalMessages: 1}, current.ID, input, minimum)
	if err != nil {
		t.Fatalf("budget containing fixed policy and knowledge rejected: %v", err)
	}
	if selected.HistoryContext.IncludedMessages != 1 || selected.Knowledge[0].ID != "fact" {
		t.Fatalf("fixed context was dropped: %+v", selected)
	}
}

func TestIncompleteHistoryForcesReviewInsteadOfSafeAutoAnswerOrClarification(t *testing.T) {
	fact := KnowledgeFact{ID: "hours", Title: "Hours", Body: "We are open from 9 to 5."}
	cases := []struct {
		name               string
		knowledge          []KnowledgeFact
		suggestion         Suggestion
		retrievalTruncated bool
	}{
		{
			name:      "cited answer",
			knowledge: []KnowledgeFact{fact},
			suggestion: Suggestion{
				Reply: "We are open from 9 to 5.", ReplyIntent: "answer", Confidence: 1,
				KnowledgeUsed: []string{fact.ID},
			},
		},
		{
			name: "approved clarification",
			suggestion: Suggestion{
				Reply: "Which location do you mean?", ReplyIntent: "clarification", Confidence: 1,
				Unanswered: []string{"location"},
			},
		},
		{
			name:               "retrieval cap omission",
			knowledge:          []KnowledgeFact{fact},
			retrievalTruncated: true,
			suggestion: Suggestion{
				Reply: "We are open from 9 to 5.", ReplyIntent: "answer", Confidence: 1,
				KnowledgeUsed: []string{fact.ID},
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			current := Message{ID: "current", Role: "user", Content: "Please help."}
			prior := Message{ID: "prior", Role: "user", Content: strings.Repeat("Earlier inquiry context. ", 200)}
			totalMessages := 2
			retrieved := []Message{prior, current}
			if test.retrievalTruncated {
				retrieved = []Message{current}
			}
			base := GenerationInput{
				Channel:        "email",
				HandoffMessage: "Our team will follow up.",
				History:        []Message{current},
				HistoryContext: HistoryContext{
					TotalMessages: totalMessages, RetrievedMessages: len(retrieved), IncludedMessages: 1,
					OmittedMessages: 1, RetrievalTruncated: test.retrievalTruncated,
					Truncated: true, Selection: historySelectionPolicy,
				},
				Knowledge: test.knowledge,
			}
			budget, err := modelInputTokenUpperBound(base)
			if err != nil {
				t.Fatal(err)
			}
			candidate := Candidate{
				MessageID: "current", OrgID: "org", ConversationID: "conversation", Channel: "email",
				ReplyMode: "safe_auto", HandoffMessage: "Our team will follow up.", MessageText: current.Content,
			}
			repository := &repositoryStub{
				candidates: []Candidate{candidate},
				knowledge:  test.knowledge,
				historyByConversation: map[string][]Message{
					"conversation": retrieved,
				},
				historyTotals: map[string]int{"conversation": totalMessages},
			}
			generator := &generatorStub{suggestion: test.suggestion}
			service, err := New(repository, generator, budget, nil)
			if err != nil {
				t.Fatal(err)
			}
			created, err := service.GeneratePending(context.Background(), 1)
			if err != nil {
				t.Fatal(err)
			}
			if created != 1 || len(repository.saved) != 1 {
				t.Fatalf("created=%d saved=%d", created, len(repository.saved))
			}
			proposal := repository.saved[0]
			if proposal.ReplyIntent != "review" || !strings.Contains(proposal.Rationale, "Human review required") || !strings.Contains(proposal.Rationale, "1 of 2") {
				t.Fatalf("incomplete context did not produce an explicit review draft: %+v", proposal)
			}
			if generator.input.HistoryContext.RetrievalTruncated != test.retrievalTruncated {
				t.Fatalf("retrieval provenance = %+v", generator.input.HistoryContext)
			}
			_, _, state, _ := automaticReplyDisposition(candidate, proposal, repository.used[0])
			if state == "queued" {
				t.Fatalf("incomplete context queued an automatic reply: %+v", proposal)
			}
		})
	}
}

type generationResult struct {
	suggestion Suggestion
	err        error
}

type sequenceGenerator struct {
	results []generationResult
}

func (g *sequenceGenerator) Generate(context.Context, GenerationInput) (Suggestion, error) {
	result := g.results[0]
	g.results = g.results[1:]
	return result.suggestion, result.err
}
