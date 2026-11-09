package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

type repositoryStub struct {
	candidates            []runtime.Candidate
	knowledge             []runtime.KnowledgeFact
	history               []Message
	historyByConversation map[string][]Message
	historyTotals         map[string]int
	relatedMessages       int
	saved                 []Outcome
	failures              []string
}

func (r *repositoryStub) Pending(context.Context, int, int) ([]runtime.Candidate, error) {
	return r.candidates, nil
}
func (r *repositoryStub) Claim(_ context.Context, item runtime.Candidate, _ int) (runtime.Candidate, bool, error) {
	return item, true, nil
}
func (*repositoryStub) ReleaseClaim(context.Context, runtime.Candidate) error { return nil }
func (r *repositoryStub) Knowledge(context.Context, string, string) ([]runtime.KnowledgeFact, error) {
	return r.knowledge, nil
}
func (r *repositoryStub) History(_ context.Context, item runtime.Candidate) (HistorySnapshot, error) {
	if history, ok := r.historyByConversation[item.ConversationID]; ok {
		total, ok := r.historyTotals[item.ConversationID]
		if !ok {
			total = len(history)
		}
		return HistorySnapshot{Messages: history, TotalMessages: total, RelatedMessages: r.relatedMessages}, nil
	}
	return HistorySnapshot{Messages: r.history, TotalMessages: len(r.history), RelatedMessages: r.relatedMessages}, nil
}
func (r *repositoryStub) SaveDraft(_ context.Context, _ runtime.Candidate, outcome Outcome) (bool, error) {
	r.saved = append(r.saved, outcome)
	return true, nil
}
func (r *repositoryStub) RecordFailure(_ context.Context, _ runtime.Candidate, reason string) error {
	r.failures = append(r.failures, reason)
	return nil
}
func (r *repositoryStub) CandidateCurrent(context.Context, runtime.Candidate) (bool, error) {
	return true, nil
}

// generatorStub plays the writing model: it returns a fixed suggestion and
// records the input it was given.
type generatorStub struct {
	suggestion Suggestion
	input      GenerationInput
	err        error
}

func (g *generatorStub) Respond(_ context.Context, messages []runtime.ModelMessage, _ []runtime.ToolDefinition) (runtime.ModelResponse, error) {
	if len(messages) == 0 {
		return runtime.ModelResponse{}, errors.New("missing model prompt")
	}
	if err := json.Unmarshal([]byte(messages[len(messages)-1].Content), &g.input); err != nil {
		return runtime.ModelResponse{}, err
	}
	if g.err != nil {
		return runtime.ModelResponse{}, g.err
	}
	body, err := json.Marshal(conformant(g.suggestion))
	return runtime.ModelResponse{Text: string(body)}, err
}

// conformant fills the arrays a real model always sends, so a stub's reply
// satisfies the reply schema.
func conformant(s Suggestion) Suggestion {
	if s.Segments == nil {
		s.Segments = []Segment{}
	}
	if s.Unanswered == nil {
		s.Unanswered = []string{}
	}
	return s
}

// verifierStub approves every claim unless told otherwise.
type verifierStub struct {
	reject string // when set, every claim is judged unsupported with this note
	err    error
	calls  int
}

func (v *verifierStub) Verify(_ context.Context, _ string, claims []VerifyClaim) (Verification, error) {
	v.calls++
	if v.err != nil {
		return Verification{}, v.err
	}
	results := make([]ClaimVerdict, 0, len(claims))
	for _, claim := range claims {
		results = append(results, ClaimVerdict{Index: claim.Index, Supported: v.reject == "", Note: v.reject})
	}
	return Verification{Results: results}, nil
}

var testUnansweredRecorder UnansweredQuestionRecorder = func(context.Context, string, string, string) error { return nil }

func newService(t *testing.T, repository Repository, model runtime.Model, verifier ClaimVerifier, budget int) *Service {
	t.Helper()
	service, err := New(repository, model, verifier, budget, runtime.DefaultLoopConfig(), nil, testUnansweredRecorder)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

// hoursAnswer is a correct, flexible answer built from hoursEntry.
func hoursAnswer() Suggestion {
	return Suggestion{
		ReplyIntent: "answer", Confidence: 0.9, Unanswered: []string{},
		Segments: []Segment{courtesy("Hi there!"), fact("Yes, we are open weekdays from 9 am to 5 pm.", hoursEntry.ID, hoursQuote)},
	}
}

func TestGeneratePendingPersistsTheCheckedOutcomeWithItsCitedKnowledge(t *testing.T) {
	repository := &repositoryStub{
		candidates: []runtime.Candidate{{MessageID: "message-1", OrgID: "org-1", AgentID: "agent-1", AgentVersion: 1, ConversationID: "conversation-1", Channel: "email", Subject: "Hours?", AgentGuidance: "Use a warm tone.", SafetyRules: "Never request passwords.", HandoffMessage: "Our team will follow up.", ResponseMode: "safe_auto"}},
		knowledge:  []runtime.KnowledgeFact{hoursEntry},
		history:    []Message{{ID: "message-1", Role: "user", Content: "Are you open today?"}},
	}
	generator, verifier := &generatorStub{suggestion: hoursAnswer()}, &verifierStub{}
	service := newService(t, repository, generator, verifier, 10000)

	created, err := service.GeneratePending(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if created != 1 || len(repository.saved) != 1 {
		t.Fatalf("created=%d saved=%d, want one", created, len(repository.saved))
	}
	outcome := repository.saved[0]
	if outcome.Decision() != "send" || outcome.Disposition.Body != "Hi there! Yes, we are open weekdays from 9 am to 5 pm." || verifier.calls != 1 {
		t.Fatalf("outcome = %+v (verifier calls %d)", outcome.Disposition, verifier.calls)
	}
	if cited := outcome.CitedFacts(); len(cited) != 1 || cited[0].ID != hoursEntry.ID || cited[0].Score != 0 {
		t.Errorf("cited facts = %+v", cited)
	}
	if len(generator.input.History) != 1 || generator.input.AgentGuidance != "Use a warm tone." || generator.input.SafetyRules != "Never request passwords." || generator.input.HandoffMessage != "Our team will follow up." || len(generator.input.Knowledge) != 1 {
		t.Errorf("generator input = %+v", generator.input)
	}
}

func TestAFailedClaimCheckHoldsTheReplyInsteadOfSendingIt(t *testing.T) {
	for name, verifier := range map[string]*verifierStub{
		"the quote does not support the claim": {reject: "the quote says nothing about Tuesdays"},
		"the verifier is unavailable":          {err: errors.New("throttled")},
	} {
		t.Run(name, func(t *testing.T) {
			repository := &repositoryStub{
				candidates: []runtime.Candidate{{MessageID: "m", OrgID: "o", AgentID: "a", AgentVersion: 1, ConversationID: "c", HandoffMessage: "We will follow up.", ResponseMode: "safe_auto"}},
				knowledge:  []runtime.KnowledgeFact{hoursEntry},
				history:    []Message{{ID: "m", Role: "user", Content: "Open on Tuesdays?"}},
			}
			service := newService(t, repository, &generatorStub{suggestion: hoursAnswer()}, verifier, 10000)
			if created, err := service.GeneratePending(context.Background(), 1); err != nil || created != 1 {
				t.Fatalf("created=%d err=%v", created, err)
			}
			if got := repository.saved[0]; got.Decision() != "hold" || got.Disposition.State != "skipped" || got.Disposition.RequestID != "" {
				t.Fatalf("a reply that failed verification was not held: %+v", got.Disposition)
			}
		})
	}
}

func TestAFabricatedFactIsHeldWithoutCallingTheVerifier(t *testing.T) {
	repository := &repositoryStub{
		candidates: []runtime.Candidate{{MessageID: "m", OrgID: "o", AgentID: "a", AgentVersion: 1, ConversationID: "c", HandoffMessage: "We will follow up.", ResponseMode: "safe_auto"}},
		knowledge:  []runtime.KnowledgeFact{hoursEntry},
		history:    []Message{{ID: "m", Role: "user", Content: "Open on Saturday?"}},
	}
	invented := hoursAnswer()
	invented.Segments = append(invented.Segments, fact("We are also open Saturday 10 to 2.", hoursEntry.ID, hoursQuote))
	verifier := &verifierStub{}
	service := newService(t, repository, &generatorStub{suggestion: invented}, verifier, 10000)
	if _, err := service.GeneratePending(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	got := repository.saved[0]
	if got.Decision() != "hold" || got.Disposition.Hold.Code != FindingNewFact || verifier.calls != 0 {
		t.Fatalf("decision=%s hold=%+v verifier calls=%d", got.Decision(), got.Disposition.Hold, verifier.calls)
	}
}

func TestADraftOnlyPolicyNeverSendsAndSpendsNoVerifierCall(t *testing.T) {
	repository := &repositoryStub{
		candidates: []runtime.Candidate{{MessageID: "m", OrgID: "o", AgentID: "a", AgentVersion: 1, ConversationID: "c", HandoffMessage: "We will follow up.", ResponseMode: "draft_only"}},
		knowledge:  []runtime.KnowledgeFact{hoursEntry},
		history:    []Message{{ID: "m", Role: "user", Content: "Hours?"}},
	}
	verifier := &verifierStub{}
	service := newService(t, repository, &generatorStub{suggestion: hoursAnswer()}, verifier, 10000)
	if _, err := service.GeneratePending(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if got := repository.saved[0]; got.Decision() != "draft" || verifier.calls != 0 {
		t.Fatalf("decision=%s verifier calls=%d", got.Decision(), verifier.calls)
	}
}

func TestTestRunsTheLivePipelineAndNeverPersists(t *testing.T) {
	repository := &repositoryStub{knowledge: []runtime.KnowledgeFact{hoursEntry}}
	generator := &generatorStub{suggestion: hoursAnswer()}
	service := newService(t, repository, generator, &verifierStub{}, 10000)
	outcome, err := service.Test(context.Background(), TestInput{OrgID: "org-1", Channel: "email", Message: "When do you open?", Guidance: "Be concise", Safety: "Never request passwords", Handoff: "Our team will follow up."})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Decision() != "send" || len(outcome.Retrieved) != 1 || outcome.Proposal.Reply() == "" || len(outcome.Checks) == 0 {
		t.Fatalf("outcome = %+v", outcome)
	}
	if generator.input.Channel != "email" || generator.input.SafetyRules != "Never request passwords" || len(generator.input.Knowledge) != 1 {
		t.Fatalf("generation input = %+v", generator.input)
	}
	if len(repository.saved) != 0 || len(repository.failures) != 0 {
		t.Fatalf("a test wrote production drafts: saved=%v failures=%v", repository.saved, repository.failures)
	}
}

func TestTestUsesEarlierTurnsSoAFollowUpCanBeTried(t *testing.T) {
	repository := &repositoryStub{knowledge: []runtime.KnowledgeFact{hoursEntry}}
	generator := &generatorStub{suggestion: hoursAnswer()}
	service := newService(t, repository, generator, &verifierStub{}, 10000)
	_, err := service.Test(context.Background(), TestInput{OrgID: "o", Message: "And Sundays?", Handoff: "We will follow up.",
		Earlier: []Message{{Role: "user", Content: "Are you open?"}, {Role: "assistant", Content: "Yes, 9 to 5."}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := generator.input.History; len(got) != 3 || got[2].Content != "And Sundays?" || got[0].Role != "user" || got[1].Role != "assistant" {
		t.Fatalf("history = %+v", got)
	}
}

func TestTestRefusesAnUnsupportedAnswerThatCitesNothing(t *testing.T) {
	invented := Suggestion{ReplyIntent: "answer", Unanswered: []string{}, Segments: []Segment{fact("We guarantee delivery tomorrow.", "invented", "guaranteed delivery tomorrow")}}
	service := newService(t, &repositoryStub{}, &generatorStub{suggestion: invented}, &verifierStub{}, 10000)
	outcome, err := service.Test(context.Background(), TestInput{OrgID: "o", Message: "When will it arrive?", Handoff: "A teammate will follow up."})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Decision() != "hold" || outcome.Disposition.Hold == nil {
		t.Fatalf("decision = %s hold = %+v", outcome.Decision(), outcome.Disposition.Hold)
	}
}

func TestAReplyThatBreaksTheSchemaIsHeldAsIsForAPerson(t *testing.T) {
	repository := &repositoryStub{
		candidates: []runtime.Candidate{{MessageID: "m", OrgID: "o", AgentID: "a", AgentVersion: 1, ConversationID: "c", HandoffMessage: "We will follow up.", ResponseMode: "safe_auto"}},
		knowledge:  []runtime.KnowledgeFact{hoursEntry},
		history:    []Message{{ID: "m", Role: "user", Content: "Hours?"}},
	}
	// An empty text is what some models emit; the schema forbids it.
	broken := Suggestion{ReplyIntent: "answer", Segments: []Segment{{Kind: SegmentFact, Text: "", EntryID: hoursEntry.ID, Quote: hoursQuote}}}
	verifier := &verifierStub{}
	service := newService(t, repository, &generatorStub{suggestion: broken}, verifier, 10000)
	if created, err := service.GeneratePending(context.Background(), 1); err != nil || created != 1 {
		t.Fatalf("created=%d err=%v", created, err)
	}
	got := repository.saved[0]
	if got.Decision() != "hold" || got.Disposition.Hold.Code != HoldInvalidReply || got.Disposition.Body == "" || verifier.calls != 0 {
		t.Fatalf("a schema-breaking reply must be held for a person with its raw text: %+v", got.Disposition)
	}
}

func TestAReplyWhoseTextIsOnlyWhitespaceIsAFailedGenerationNotABlankDraft(t *testing.T) {
	repository := &repositoryStub{
		candidates: []runtime.Candidate{{MessageID: "m", OrgID: "o", AgentID: "a", AgentVersion: 1, ConversationID: "c", HandoffMessage: "We will follow up.", ResponseMode: "safe_auto"}},
		knowledge:  []runtime.KnowledgeFact{hoursEntry},
		history:    []Message{{ID: "m", Role: "user", Content: "Hours?"}},
	}
	blank := Suggestion{ReplyIntent: "answer", Segments: []Segment{{Kind: SegmentFact, Text: "   ", EntryID: hoursEntry.ID, Quote: hoursQuote}}}
	service := newService(t, repository, &generatorStub{suggestion: blank}, &verifierStub{}, 10000)
	created, err := service.GeneratePending(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if created != 0 || len(repository.saved) != 0 || len(repository.failures) != 1 {
		t.Fatalf("created=%d saved=%d failures=%v: a reply with no text must be recorded as a failure", created, len(repository.saved), repository.failures)
	}
}

func TestGeneratePendingRecordsGeneratorFailureAndContinues(t *testing.T) {
	repository := &repositoryStub{
		candidates: []runtime.Candidate{{MessageID: "message-1", OrgID: "org-1", AgentID: "agent-1", AgentVersion: 1, HandoffMessage: "Team will follow up.", ConversationID: "conversation-1"}, {MessageID: "message-2", OrgID: "org-1", AgentID: "agent-1", AgentVersion: 1, HandoffMessage: "Team will follow up.", ConversationID: "conversation-2"}},
		historyByConversation: map[string][]Message{
			"conversation-1": {{ID: "message-1", Role: "user", Content: "Question"}},
			"conversation-2": {{ID: "message-2", Role: "user", Content: "Question"}},
		},
	}
	generator := &sequenceGenerator{results: []generationResult{
		{err: errors.New("provider unavailable")},
		{suggestion: Suggestion{ReplyIntent: "team_followup", Unanswered: []string{}}},
	}}
	service := newService(t, repository, generator, &verifierStub{}, 10000)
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
		AgentGuidance:  "Be concise and kind.",
		HandoffMessage: "Our team will follow up.",
		Knowledge:      []runtime.KnowledgeFact{{ID: "fact", Title: "Billing", Body: strings.Repeat("Approved billing guidance. ", 30)}},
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
		AgentGuidance:  strings.Repeat("Organization guidance. ", 20),
		HandoffMessage: "Escalate to the team.",
		History:        []Message{current},
		HistoryContext: HistoryContext{TotalMessages: 1, RetrievedMessages: 1, IncludedMessages: 1, Selection: historySelectionPolicy},
		Knowledge:      []runtime.KnowledgeFact{{ID: "fact", Body: strings.Repeat("Approved fact. ", 30)}},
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

func TestIncompleteHistoryForcesReviewInsteadOfAutomaticSending(t *testing.T) {
	cases := []struct {
		name               string
		suggestion         Suggestion
		retrievalTruncated bool
	}{
		{"a cited answer", hoursAnswer(), false},
		{"a clarification", Suggestion{ReplyIntent: "clarification", Unanswered: []string{"location"}, Segments: []Segment{question("Which location do you mean?")}}, false},
		{"a retrieval cap omission", hoursAnswer(), true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			current := Message{ID: "current", Role: "user", Content: "Please help."}
			prior := Message{ID: "prior", Role: "user", Content: strings.Repeat("Earlier inquiry context. ", 200)}
			retrieved := []Message{prior, current}
			if test.retrievalTruncated {
				retrieved = []Message{current}
			}
			base := GenerationInput{
				Channel: "email", HandoffMessage: "Our team will follow up.", History: []Message{current},
				HistoryContext: HistoryContext{TotalMessages: 2, RetrievedMessages: len(retrieved), IncludedMessages: 1, OmittedMessages: 1, RetrievalTruncated: test.retrievalTruncated, Truncated: true, Selection: historySelectionPolicy},
				Knowledge:      []runtime.KnowledgeFact{hoursEntry},
			}
			budget, err := modelInputTokenUpperBound(base)
			if err != nil {
				t.Fatal(err)
			}
			candidate := runtime.Candidate{MessageID: "current", OrgID: "org", AgentID: "agent", AgentVersion: 1, ConversationID: "conversation", Channel: "email", ResponseMode: "safe_auto", HandoffMessage: "Our team will follow up.", MessageText: current.Content}
			repository := &repositoryStub{
				candidates: []runtime.Candidate{candidate}, knowledge: []runtime.KnowledgeFact{hoursEntry},
				historyByConversation: map[string][]Message{"conversation": retrieved}, historyTotals: map[string]int{"conversation": 2},
			}
			generator := &generatorStub{suggestion: test.suggestion}
			service := newService(t, repository, generator, &verifierStub{}, budget)
			if created, err := service.GeneratePending(context.Background(), 1); err != nil || created != 1 {
				t.Fatalf("created=%d err=%v", created, err)
			}
			got := repository.saved[0]
			if got.Disposition.Intent != "review" || got.Disposition.State != "skipped" || got.Disposition.Hold.Code != HoldHistoryContext || !strings.Contains(got.Proposal.Rationale, "1 of 2") {
				t.Fatalf("incomplete context did not produce a held review draft: %+v / %+v", got.Disposition, got.Proposal.Rationale)
			}
			if generator.input.HistoryContext.RetrievalTruncated != test.retrievalTruncated {
				t.Fatalf("retrieval provenance = %+v", generator.input.HistoryContext)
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

func (g *sequenceGenerator) Respond(_ context.Context, _ []runtime.ModelMessage, _ []runtime.ToolDefinition) (runtime.ModelResponse, error) {
	result := g.results[0]
	g.results = g.results[1:]
	if result.err != nil {
		return runtime.ModelResponse{}, result.err
	}
	body, err := json.Marshal(conformant(result.suggestion))
	return runtime.ModelResponse{Text: string(body)}, err
}

func TestLinkedCustomerHistoryRequiresReviewAndRetainsChannelProvenance(t *testing.T) {
	current := Message{ID: "current", Role: "user", Content: "Continue my invoice question", ConversationID: "wa-thread", Channel: "whatsapp"}
	prior := Message{ID: "prior", Role: "user", Content: "The invoice is INV-123", ConversationID: "email-thread", Channel: "email"}
	repository := &repositoryStub{candidates: []runtime.Candidate{{MessageID: "current", OrgID: "org", AgentID: "agent", AgentVersion: 1, HandoffMessage: "Team will follow up.", ConversationID: "wa-thread", Channel: "whatsapp", ResponseMode: "safe_auto"}}, history: []Message{prior, current}, relatedMessages: 1}
	generator := &generatorStub{suggestion: Suggestion{ReplyIntent: "clarification", Unanswered: []string{"invoice detail"}, Segments: []Segment{question("Which invoice detail do you need?")}}}
	service := newService(t, repository, generator, &verifierStub{}, 10000)
	if count, err := service.GeneratePending(context.Background(), 1); err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	if generator.input.HistoryContext.RelatedMessages != 1 || len(generator.input.History) != 2 || generator.input.History[0].Channel != "email" {
		t.Fatalf("input=%+v", generator.input)
	}
	got := repository.saved[0]
	if got.Disposition.Intent != "review" || !strings.Contains(got.Proposal.Rationale, "other conversations") {
		t.Fatalf("unsafe linked context outcome=%+v", got.Disposition)
	}
}
