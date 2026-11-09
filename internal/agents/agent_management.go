package agents

import (
	"context"
	"errors"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"strings"
	"time"
)

var (
	ErrAgentRevisionConflict = errors.New("agents: agent revision conflict")
	ErrAgentNotPublishable   = errors.New("agents: agent draft is not publishable")
	ErrInvalidAgentName      = errors.New("agent name must be between 1 and 120 characters")
	ErrInvalidAgentGuidance  = errors.New("agent guidance must be at most 4000 characters")
	ErrInvalidAgentSafety    = errors.New("agent safety rules must be at most 4000 characters")
)

type AgentState struct {
	ID                  string
	Name                string
	Instructions        string
	SafetyRules         string
	QualificationFields []QualificationField
	Revision            int64
	ActiveVersion       int64
}

type AgentVersion struct {
	Version             int64
	Name                string
	Instructions        string
	SafetyRules         string
	Knowledge           []byte
	AllowedTools        []string
	QualificationFields []QualificationField
	Author              string
	PublishedAt         time.Time
	Active              bool
}

type AgentStore interface {
	ListAgents(context.Context, string) ([]AgentState, error)
	GetAgent(context.Context, string, string) (AgentState, error)
	CreateAgent(context.Context, string, string, string, string, string, []QualificationField) (AgentState, error)
	UpdateAgent(context.Context, string, string, string, int64, string, string, string, []QualificationField) (AgentState, error)
	PublishAgent(context.Context, string, string, string, int64) (int64, error)
	RollbackAgent(context.Context, string, string, string, int64) error
	AgentVersions(context.Context, string, string) ([]AgentVersion, error)
	ActiveAgentVersion(context.Context, string, string) (AgentVersion, error)
}

// AgentManager owns draft and published-version transitions.
type AgentManager struct{ store AgentStore }

func NewAgentManager(store AgentStore) (*AgentManager, error) {
	if store == nil {
		return nil, errors.New("agents: Agent store is required")
	}
	return &AgentManager{store: store}, nil
}

func (m *AgentManager) List(ctx context.Context, org string) ([]AgentState, error) {
	return m.store.ListAgents(ctx, org)
}

func (m *AgentManager) Get(ctx context.Context, org, id string) (AgentState, error) {
	return m.store.GetAgent(ctx, org, id)
}

func (m *AgentManager) Create(ctx context.Context, org, actor, name, guidance, safety string, qualificationFields ...[]QualificationField) (AgentState, error) {
	name, guidance, safety = strings.TrimSpace(name), strings.TrimSpace(guidance), strings.TrimSpace(safety)
	if err := validateAgentDraft(name, guidance, safety); err != nil {
		return AgentState{}, err
	}
	if len(qualificationFields) > 1 {
		return AgentState{}, ErrInvalidQualificationFields
	}
	fields, err := normalizeQualificationFields(oneQualificationFieldList(qualificationFields))
	if err != nil {
		return AgentState{}, err
	}
	return m.store.CreateAgent(ctx, org, actor, name, guidance, safety, fields)
}

func (m *AgentManager) Update(ctx context.Context, org, id, actor string, revision int64, name, guidance, safety string, qualificationFields ...[]QualificationField) (AgentState, error) {
	name, guidance, safety = strings.TrimSpace(name), strings.TrimSpace(guidance), strings.TrimSpace(safety)
	if revision < 1 {
		return AgentState{}, ErrAgentRevisionConflict
	}
	if err := validateAgentDraft(name, guidance, safety); err != nil {
		return AgentState{}, err
	}
	if len(qualificationFields) > 1 {
		return AgentState{}, ErrInvalidQualificationFields
	}
	fields, err := normalizeQualificationFields(oneQualificationFieldList(qualificationFields))
	if err != nil {
		return AgentState{}, err
	}
	return m.store.UpdateAgent(ctx, org, id, actor, revision, name, guidance, safety, fields)
}

func oneQualificationFieldList(fields [][]QualificationField) []QualificationField {
	if len(fields) == 1 {
		return fields[0]
	}
	return nil
}

func (m *AgentManager) Publish(ctx context.Context, org, id, actor string, revision int64) (int64, error) {
	if revision < 1 {
		return 0, ErrAgentRevisionConflict
	}
	return m.store.PublishAgent(ctx, org, id, actor, revision)
}

func (m *AgentManager) Rollback(ctx context.Context, org, id, actor string, version int64) error {
	if version < 1 {
		return ErrAgentNotPublishable
	}
	return m.store.RollbackAgent(ctx, org, id, actor, version)
}

func (m *AgentManager) Versions(ctx context.Context, org, id string) ([]AgentVersion, error) {
	return m.store.AgentVersions(ctx, org, id)
}

// ActiveVersion returns the immutable snapshot selected by the latest activation.
func (m *AgentManager) ActiveVersion(ctx context.Context, org, id string) (AgentVersion, error) {
	return m.store.ActiveAgentVersion(ctx, org, id)
}

func (m *AgentManager) RuntimeSnapshot(ctx context.Context, org, id string) (runtime.AgentSnapshot, error) {
	version, err := m.ActiveVersion(ctx, org, id)
	if err != nil {
		return runtime.AgentSnapshot{}, err
	}
	fields := make([]runtime.QualificationField, 0, len(version.QualificationFields))
	for _, field := range version.QualificationFields {
		fields = append(fields, runtime.QualificationField{Key: field.Key, Label: field.Label, Type: field.Type, Required: field.Required})
	}
	return runtime.AgentSnapshot{OrgID: org, AgentID: id, Version: version.Version, AllowedTools: version.AllowedTools, QualificationFields: fields}, nil
}

func validateAgentDraft(name, guidance, safety string) error {
	if len([]rune(name)) < 1 || len([]rune(name)) > 120 {
		return ErrInvalidAgentName
	}
	if len([]rune(guidance)) > 4000 {
		return ErrInvalidAgentGuidance
	}
	if len([]rune(safety)) > 4000 {
		return ErrInvalidAgentSafety
	}
	return nil
}
