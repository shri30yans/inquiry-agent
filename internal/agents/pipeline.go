package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

const maxReplyBytes = 20000

// Request is everything one Agent run needs. Live drafting and the test lab
// both build one, so they run the same prompt, tools and checks.
type Request struct {
	OrgID               string
	AgentID             string
	AgentVersion        int64
	AllowedTools        []string
	QualificationFields []runtime.QualificationField
	Candidate           runtime.Candidate
	ConversationID      string
	SourceMessageID     string
	RequestID           string
	ResponseMode        string
	// Input is the data the model receives: instructions, knowledge, history.
	Input GenerationInput
	// ReviewReason, when set, sends any non-handoff reply to a person.
	ReviewReason string
	// Simulated runs tools without side effects, for the test lab.
	Simulated bool
}

// Outcome is the full, inspectable result of one run: what the model proposed,
// every check applied to it, and what would happen to it.
type Outcome struct {
	Proposal      Suggestion
	Retrieved     []runtime.KnowledgeFact
	Findings      []Finding
	Verification  *Verification
	VerifierError string
	Disposition   Disposition
	Checks        []Check
	Elapsed       time.Duration
}

// Decision is the outcome in the words a person uses: send, hold, handoff, or
// draft when the policy never sends on its own.
func (o Outcome) Decision() string {
	switch {
	case o.Disposition.Intent == "team_followup" && o.Disposition.State == "queued":
		return "handoff"
	case o.Disposition.State == "queued":
		return "send"
	case o.Disposition.State == "not_applicable":
		return "draft"
	default:
		return "hold"
	}
}

// CitedFacts returns the knowledge entries the reply's facts rely on.
func (o Outcome) CitedFacts() []runtime.KnowledgeFact {
	cited := []runtime.KnowledgeFact{}
	for _, id := range CitedEntryIDs(o.Proposal.Segments) {
		for _, fact := range o.Retrieved {
			if fact.ID == id {
				fact.Score = 0
				cited = append(cited, fact)
			}
		}
	}
	return cited
}

// Run executes one Agent turn and decides what to do with its reply. It never
// persists anything.
func (s *Service) Run(ctx context.Context, req Request) (Outcome, error) {
	started := time.Now()
	prompt, err := json.Marshal(req.Input)
	if err != nil {
		return Outcome{}, fmt.Errorf("agents: encode runtime input: %w", err)
	}
	result, err := s.loop.Run(ctx, runtime.LoopInput{
		Snapshot:         runtime.AgentSnapshot{OrgID: req.OrgID, AgentID: req.AgentID, Version: req.AgentVersion, AllowedTools: req.AllowedTools, QualificationFields: req.QualificationFields},
		ActorID:          runtime.RuntimeActor,
		RequestID:        req.RequestID,
		ConversationID:   req.ConversationID,
		SourceMessageID:  req.SourceMessageID,
		Candidate:        req.Candidate,
		Prompt:           string(prompt),
		HandoffMessage:   req.Input.HandoffMessage,
		InitialKnowledge: req.Input.Knowledge,
		Simulated:        req.Simulated,
	})
	if err != nil {
		return Outcome{}, fmt.Errorf("agents: run agent loop: %w", err)
	}
	proposal, err := proposalFrom(result)
	if err != nil {
		return Outcome{}, err
	}
	proposal.ToolEvidence = append([]runtime.ToolOutcome(nil), result.Evidence.Tools...)
	if req.ReviewReason != "" {
		proposal.Rationale = req.ReviewReason
	}
	out := Outcome{Proposal: proposal, Retrieved: mergeKnowledge(result.Evidence.Knowledge)}
	customerText := customerWords(req.Input.History)
	if proposal.ReplyIntent != "team_followup" && proposal.Unparsed == "" {
		out.Findings = checkReply(proposal.ReplyIntent, proposal.Segments, knowledgeByID(out.Retrieved), customerText)
	}
	if s.needsVerification(req, out) {
		out.Verification, out.VerifierError = s.verify(ctx, customerText, proposal.Segments)
	}
	out.Disposition = decide(dispositionInput{
		ResponseMode: req.ResponseMode, Handoff: req.Input.HandoffMessage, Proposal: proposal,
		Findings: out.Findings, Verification: out.Verification, VerifierError: out.VerifierError, ReviewReason: req.ReviewReason,
	})
	out.Checks = summarizeChecks(out)
	out.Elapsed = time.Since(started)
	return out, nil
}

// proposalFrom reads the model's final reply. A tool-driven handoff has no
// reply to read; an unreadable reply is kept as raw text for a person.
func proposalFrom(result runtime.LoopResult) (Suggestion, error) {
	if result.Decision == runtime.DecisionHandoff {
		return Suggestion{ReplyIntent: "team_followup", Rationale: "The Agent handed this message to the team.", Unanswered: []string{}}, nil
	}
	var proposal Suggestion
	// Whatever the backend, the reply is trusted only if it satisfies the schema
	// the checks below are written for; anything else goes to a person as-is.
	if err := runtime.ConformsToSchema(runtime.ReplySchema, []byte(result.Reply)); err != nil || json.Unmarshal([]byte(result.Reply), &proposal) != nil {
		return Suggestion{ReplyIntent: "review", Unparsed: result.Reply, Unanswered: []string{}, Rationale: "Human review required: the Agent did not return a valid structured reply."}, nil
	}
	if len(proposal.Reply()) > maxReplyBytes || !utf8.ValidString(proposal.Reply()) {
		return Suggestion{}, errors.New("agents: model returned an oversized or invalid UTF-8 reply")
	}
	// A reply with no text at all has nothing to send or review. It is a failed
	// generation, retried and then recorded, never a draft with a blank body.
	if proposal.ReplyIntent != "team_followup" && proposal.Reply() == "" {
		return Suggestion{}, errors.New("agents: model returned a reply with no text")
	}
	if proposal.Confidence < 0 || proposal.Confidence > 1 {
		proposal.Confidence = 0
	}
	if proposal.Unanswered == nil {
		proposal.Unanswered = []string{}
	}
	proposal.Rationale = strings.TrimSpace(proposal.Rationale)
	return proposal, nil
}

// needsVerification is true only for a reply that could be sent automatically
// and passed the deterministic checks, so the second model call is spent only
// where its answer can change the outcome.
func (s *Service) needsVerification(req Request, out Outcome) bool {
	return req.ResponseMode == "safe_auto" && req.ReviewReason == "" && out.Proposal.ReplyIntent == "answer" &&
		len(out.Findings) == 0 && len(factClaims(out.Proposal.Segments)) > 0
}

func (s *Service) verify(ctx context.Context, customerText string, segments []Segment) (*Verification, string) {
	callCtx, cancel := context.WithTimeout(ctx, s.verifyTimeout)
	defer cancel()
	verification, err := s.verifier.Verify(callCtx, customerText, factClaims(segments))
	if err != nil {
		return nil, err.Error()
	}
	return &verification, ""
}

func factClaims(segments []Segment) []VerifyClaim {
	var claims []VerifyClaim
	for i, segment := range segments {
		if segment.Kind == SegmentFact {
			claims = append(claims, VerifyClaim{Index: i, Claim: strings.TrimSpace(segment.Text), Quote: segment.Quote})
		}
	}
	return claims
}

// customerWords is everything the customer wrote in the conversation, which is
// what a reply may repeat numbers and links from besides its quotes.
func customerWords(history []Message) string {
	var words []string
	for _, message := range history {
		if message.Role == "user" {
			words = append(words, message.Content)
		}
	}
	return strings.Join(words, "\n")
}

func knowledgeByID(facts []runtime.KnowledgeFact) map[string]runtime.KnowledgeFact {
	byID := make(map[string]runtime.KnowledgeFact, len(facts))
	for _, fact := range facts {
		byID[fact.ID] = fact
	}
	return byID
}

func mergeKnowledge(facts []runtime.KnowledgeFact) []runtime.KnowledgeFact {
	out := make([]runtime.KnowledgeFact, 0, len(facts))
	seen := make(map[string]struct{}, len(facts))
	for _, fact := range facts {
		key := fmt.Sprintf("%s:%d", fact.ID, fact.Version)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		fact.Score = 0
		out = append(out, fact)
	}
	return out
}
