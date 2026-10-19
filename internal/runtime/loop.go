package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type LoopConfig struct {
	MaxSteps     int
	CallTimeout  time.Duration
	TotalTimeout time.Duration
}

type Loop struct {
	model    Model
	registry *ToolRegistry
	config   LoopConfig
}

func NewLoop(model Model, registry *ToolRegistry, config LoopConfig) (*Loop, error) {
	if model == nil || registry == nil {
		return nil, errors.New("runtime: model and tool registry are required")
	}
	if config.MaxSteps <= 0 || config.CallTimeout <= 0 || config.TotalTimeout <= 0 {
		return nil, errors.New("runtime: positive loop limits are required")
	}
	return &Loop{model: model, registry: registry, config: config}, nil
}

func (l *Loop) Run(ctx context.Context, input LoopInput) (LoopResult, error) {
	if input.Snapshot.OrgID == "" || input.Snapshot.AgentID == "" || input.Snapshot.Version < 1 || input.ActorID == "" || input.RequestID == "" || strings.TrimSpace(input.HandoffMessage) == "" {
		return LoopResult{}, errors.New("runtime: tenant, published Agent, actor, request id and policy handoff message are required")
	}
	ctx, cancel := context.WithTimeout(ctx, l.config.TotalTimeout)
	defer cancel()
	definitions, err := l.registry.allowed(input.Snapshot.AllowedTools)
	if err != nil {
		return LoopResult{}, err
	}
	messages := []ModelMessage{{Role: "user", Content: input.Prompt}}
	result := LoopResult{Decision: DecisionAnswer, Evidence: Evidence{Tools: []ToolOutcome{}, Knowledge: append([]KnowledgeFact(nil), input.InitialKnowledge...)}}
	for step := 0; step < l.config.MaxSteps; step++ {
		if err := ctx.Err(); err != nil {
			return LoopResult{}, err
		}
		callCtx, stop := context.WithTimeout(ctx, l.config.CallTimeout)
		response, callErr := l.model.Respond(callCtx, messages, definitions)
		stop()
		if callErr != nil {
			return LoopResult{}, callErr
		}
		if len(response.ToolCalls) == 0 {
			if err := ctx.Err(); err != nil {
				return LoopResult{}, err
			}
			result.Reply = strings.TrimSpace(response.Text)
			if result.Reply == "" {
				return LoopResult{}, errors.New("runtime: model returned an empty final reply")
			}
			if response.Decision == DecisionRefused {
				result.Decision = DecisionRefused
			} else if response.Decision != "" && response.Decision != DecisionAnswer {
				return LoopResult{}, errors.New("runtime: model returned an invalid decision")
			}
			if hasUnconfirmed(result.Evidence.Tools) {
				result.Decision = DecisionHandoff
				result.Reply = input.HandoffMessage
			}
			return result, nil
		}
		messages = append(messages, ModelMessage{Role: "assistant", Content: response.Text, ToolCalls: response.ToolCalls})
		for _, call := range response.ToolCalls {
			if err := ctx.Err(); err != nil {
				return LoopResult{}, err
			}
			outcome := ToolOutcome{CallID: call.ID, Name: call.Name, State: "requested", Simulated: input.Simulated}
			result.Evidence.Tools = append(result.Evidence.Tools, outcome)
			tool, ok := l.registry.get(call.Name)
			if !ok || !contains(input.Snapshot.AllowedTools, call.Name) {
				result.Evidence.Tools = append(result.Evidence.Tools, ToolOutcome{CallID: call.ID, Name: call.Name, State: "failed", Detail: "tool not allowed by published Agent", Simulated: input.Simulated})
				return LoopResult{}, errors.New("runtime: tool is not allowed by published Agent")
			}
			if err := validateToolArguments(tool.Definition().InputSchema, call.Arguments); err != nil {
				result.Evidence.Tools = append(result.Evidence.Tools, ToolOutcome{CallID: call.ID, Name: call.Name, State: "failed", Detail: "invalid arguments", Simulated: input.Simulated})
				return LoopResult{}, err
			}
			invocation := ToolInvocation{Call: call, OrgID: input.Snapshot.OrgID, ActorID: input.ActorID, RequestID: input.RequestID + ":" + call.ID, ConversationID: input.ConversationID, SourceMessageID: input.SourceMessageID, Simulated: input.Simulated, Candidate: input.Candidate, QualificationFields: input.Snapshot.QualificationFields}
			if err := tool.Authorize(ctx, invocation); err != nil {
				result.Evidence.Tools = append(result.Evidence.Tools, ToolOutcome{CallID: call.ID, Name: call.Name, State: "failed", Detail: "actor or tenant is not permitted", Simulated: input.Simulated})
				return LoopResult{}, err
			}
			result.Evidence.Tools = append(result.Evidence.Tools, ToolOutcome{CallID: call.ID, Name: call.Name, State: "executed", Simulated: input.Simulated})
			toolCtx, toolCancel := context.WithTimeout(ctx, l.config.CallTimeout)
			toolResult, runErr := tool.Run(toolCtx, invocation)
			toolCancel()
			if err := ctx.Err(); err != nil {
				return LoopResult{}, err
			}
			if runErr != nil {
				result.Evidence.Tools = append(result.Evidence.Tools, ToolOutcome{CallID: call.ID, Name: call.Name, State: "failed", Simulated: input.Simulated})
				messages = append(messages, ModelMessage{Role: "tool", ToolCallID: call.ID, Content: "Tool failed; do not claim success."})
				continue
			}
			if toolResult.Confirmed {
				result.Evidence.Tools = append(result.Evidence.Tools, ToolOutcome{CallID: call.ID, Name: call.Name, State: "confirmed", Simulated: input.Simulated})
			} else {
				result.Evidence.Tools = append(result.Evidence.Tools, ToolOutcome{CallID: call.ID, Name: call.Name, State: "unknown", Detail: "outcome not confirmed", Simulated: input.Simulated})
			}
			for _, fact := range toolResult.Knowledge {
				result.Evidence.Knowledge = append(result.Evidence.Knowledge, fact)
			}
			messages = append(messages, ModelMessage{Role: "tool", ToolCallID: call.ID, Content: toolResult.Content})
			if toolResult.Handoff {
				result.Decision = DecisionHandoff
				result.Reply = input.HandoffMessage
				return result, nil
			}
		}
	}
	return LoopResult{Decision: DecisionHandoff, Reply: input.HandoffMessage, Evidence: result.Evidence}, nil
}

func hasUnconfirmed(outcomes []ToolOutcome) bool {
	final := make(map[string]ToolOutcome, len(outcomes))
	for _, outcome := range outcomes {
		if outcome.State == "confirmed" || outcome.State == "failed" || outcome.State == "unknown" {
			final[outcome.CallID] = outcome
		}
	}
	for _, outcome := range final {
		if outcome.State != "confirmed" {
			return true
		}
	}
	return false
}
func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func validateToolArguments(schema, raw json.RawMessage) error {
	var spec struct {
		Type       string   `json:"type"`
		Required   []string `json:"required"`
		Properties map[string]struct {
			Type string `json:"type"`
		} `json:"properties"`
		AdditionalProperties *bool `json:"additionalProperties"`
	}
	if err := json.Unmarshal(schema, &spec); err != nil {
		return err
	}
	var input map[string]json.RawMessage
	if !json.Valid(raw) || json.Unmarshal(raw, &input) != nil || input == nil {
		return errors.New("runtime: tool arguments must be a JSON object")
	}
	for _, key := range spec.Required {
		if _, ok := input[key]; !ok {
			return fmt.Errorf("runtime: missing required tool argument %q", key)
		}
	}
	for key, value := range input {
		property, ok := spec.Properties[key]
		if !ok {
			if spec.AdditionalProperties == nil || *spec.AdditionalProperties {
				continue
			}
			return fmt.Errorf("runtime: unexpected tool argument %q", key)
		}
		var decoded any
		if err := json.Unmarshal(value, &decoded); err != nil {
			return err
		}
		valid := (property.Type == "string" && func() bool { _, ok := decoded.(string); return ok }()) || (property.Type == "number" && func() bool { _, ok := decoded.(float64); return ok }()) || (property.Type == "boolean" && func() bool { _, ok := decoded.(bool); return ok }()) || property.Type == "" || property.Type == "object" && func() bool { _, ok := decoded.(map[string]any); return ok }() || property.Type == "array" && func() bool { _, ok := decoded.([]any); return ok }()
		if !valid {
			return fmt.Errorf("runtime: tool argument %q has invalid type", key)
		}
	}
	return nil
}
