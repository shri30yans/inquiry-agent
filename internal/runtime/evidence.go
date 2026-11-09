package runtime

// Candidate is the authority snapshot for one inbound reply generation.
type Candidate struct {
	ClaimToken          string
	MessageID           string
	OrgID               string
	AccountID           string
	ConversationID      string
	Channel             string
	Subject             string
	HandlingPolicyID    string
	AgentID             string
	AgentVersion        int64
	AllowedTools        []string
	QualificationFields []QualificationField
	AgentGuidance       string
	SafetyRules         string
	ResponseMode        string
	HandoffMessage      string
	MessageText         string
}

// KnowledgeFact is a published workspace fact available to the model.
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

type Decision string

const (
	DecisionAnswer  Decision = "answer"
	DecisionHandoff Decision = "handoff"
	DecisionRefused Decision = "refused"
)

type Evidence struct {
	Knowledge []KnowledgeFact `json:"knowledge,omitempty"`
	Tools     []ToolOutcome   `json:"tools,omitempty"`
}

type LoopResult struct {
	Reply    string   `json:"reply"`
	Decision Decision `json:"decision"`
	Evidence Evidence `json:"evidence"`
}

// AgentSnapshot is copied from an immutable published version for production runs.
type AgentSnapshot struct {
	OrgID               string
	AgentID             string
	Version             int64
	AllowedTools        []string
	QualificationFields []QualificationField
}

type QualificationField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

type LoopInput struct {
	Snapshot         AgentSnapshot
	ActorID          string
	RequestID        string
	ConversationID   string
	SourceMessageID  string
	Candidate        Candidate
	Prompt           string
	HandoffMessage   string
	InitialKnowledge []KnowledgeFact
	Simulated        bool
}
