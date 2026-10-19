package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type scriptedModel struct {
	responses []ModelResponse
	calls     int
}

func (m *scriptedModel) Respond(context.Context, []ModelMessage, []ToolDefinition) (ModelResponse, error) {
	if m.calls >= len(m.responses) {
		return ModelResponse{}, errors.New("unexpected model call")
	}
	r := m.responses[m.calls]
	m.calls++
	return r, nil
}

type scriptedTool struct {
	runs      int
	effects   int
	denied    bool
	confirmed bool
	last      ToolInvocation
	completed map[string]ToolResult
}

func (*scriptedTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "update_contact", InputSchema: json.RawMessage(`{"type":"object","required":["field","value"],"properties":{"field":{"type":"string"},"value":{"type":"string"}},"additionalProperties":false}`)}
}
func (t *scriptedTool) Authorize(_ context.Context, invocation ToolInvocation) error {
	if invocation.OrgID != "org-a" || invocation.ActorID != "actor-a" || t.denied {
		return errors.New("cross-tenant or actor denied")
	}
	return nil
}
func (t *scriptedTool) Run(_ context.Context, invocation ToolInvocation) (ToolResult, error) {
	t.runs++
	t.last = invocation
	if t.completed == nil {
		t.completed = make(map[string]ToolResult)
	}
	if result, ok := t.completed[invocation.RequestID]; ok {
		return result, nil
	}
	t.effects++
	result := ToolResult{Content: "updated", Confirmed: t.confirmed}
	t.completed[invocation.RequestID] = result
	return result, nil
}
func runtimeLoop(t *testing.T, model *scriptedModel, tool *scriptedTool, steps int) *Loop {
	t.Helper()
	registry, err := NewToolRegistry(tool)
	if err != nil {
		t.Fatal(err)
	}
	loop, err := NewLoop(model, registry, LoopConfig{MaxSteps: steps, CallTimeout: time.Second, TotalTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return loop
}
func runtimeSnapshot() AgentSnapshot {
	return AgentSnapshot{OrgID: "org-a", AgentID: "agent-a", Version: 1, AllowedTools: []string{"update_contact"}}
}
func loopInput(snapshot AgentSnapshot, request, prompt string) LoopInput {
	return LoopInput{Snapshot: snapshot, ActorID: "actor-a", RequestID: request, Prompt: prompt, HandoffMessage: "A teammate will follow up."}
}
func updateCall() ToolCall {
	return ToolCall{ID: "call-1", Name: "update_contact", Arguments: json.RawMessage(`{"field":"name","value":"A"}`)}
}

func TestLoopAllowsPublishedToolAndRecordsConfirmation(t *testing.T) {
	model := &scriptedModel{responses: []ModelResponse{{ToolCalls: []ToolCall{updateCall()}}, {Text: "The contact was updated."}}}
	tool := &scriptedTool{confirmed: true}
	loop := runtimeLoop(t, model, tool, 3)
	result, err := loop.Run(context.Background(), loopInput(runtimeSnapshot(), "request-1", "change name"))
	if err != nil || result.Decision != DecisionAnswer || lastToolState(result.Evidence.Tools, "call-1") != "confirmed" || tool.runs != 1 || tool.last.RequestID != "request-1:call-1" {
		t.Fatalf("result=%+v tool=%+v err=%v", result, tool, err)
	}
}
func TestLoopRejectsDeniedInvalidAndCrossTenantCalls(t *testing.T) {
	for _, tc := range []struct {
		name    string
		allowed []string
		args    string
		denied  bool
	}{
		{"not published", nil, `{"field":"name","value":"A"}`, false},
		{"invalid schema", []string{"update_contact"}, `{"field":true}`, false},
		{"cross tenant", []string{"update_contact"}, `{"field":"name","value":"A"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool := &scriptedTool{denied: tc.denied}
			call := updateCall()
			call.Arguments = json.RawMessage(tc.args)
			model := &scriptedModel{responses: []ModelResponse{{ToolCalls: []ToolCall{call}}}}
			snapshot := runtimeSnapshot()
			snapshot.AllowedTools = tc.allowed
			_, err := runtimeLoop(t, model, tool, 2).Run(context.Background(), loopInput(snapshot, "req", "go"))
			if err == nil || tool.runs != 0 {
				t.Fatalf("err=%v runs=%d", err, tool.runs)
			}
		})
	}
}
func TestLoopStepLimitAndTimeout(t *testing.T) {
	tool := &scriptedTool{confirmed: true}
	model := &scriptedModel{responses: []ModelResponse{{ToolCalls: []ToolCall{updateCall()}}, {ToolCalls: []ToolCall{updateCall()}}}}
	result, err := runtimeLoop(t, model, tool, 1).Run(context.Background(), loopInput(runtimeSnapshot(), "req", "go"))
	if err != nil || result.Decision != DecisionHandoff || tool.runs != 1 {
		t.Fatalf("step result=%+v runs=%d err=%v", result, tool.runs, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = runtimeLoop(t, &scriptedModel{}, tool, 2).Run(ctx, loopInput(runtimeSnapshot(), "req", "go"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("timeout/cancel error=%v", err)
	}
	deadlineModel := &deadlineModel{}
	loop, err := NewLoop(deadlineModel, mustRegistry(t, &scriptedTool{}), LoopConfig{MaxSteps: 1, CallTimeout: 10 * time.Millisecond, TotalTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = loop.Run(context.Background(), loopInput(runtimeSnapshot(), "req", "go"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("per-call timeout error=%v", err)
	}
}
func TestLoopNeverClaimsUnconfirmedActionAndTakeoverCancellationStopsWork(t *testing.T) {
	tool := &scriptedTool{}
	model := &scriptedModel{responses: []ModelResponse{{ToolCalls: []ToolCall{updateCall()}}, {Text: "Done, I updated it."}}}
	result, err := runtimeLoop(t, model, tool, 3).Run(context.Background(), loopInput(runtimeSnapshot(), "req", "go"))
	if err != nil || result.Decision != DecisionHandoff || strings.Contains(strings.ToLower(result.Reply), "updated") || lastToolState(result.Evidence.Tools, "call-1") != "unknown" {
		t.Fatalf("unconfirmed result=%+v err=%v", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	blocking := &cancelTool{cancel: cancel}
	registry, _ := NewToolRegistry(blocking)
	loop, _ := NewLoop(&scriptedModel{responses: []ModelResponse{{ToolCalls: []ToolCall{{ID: "x", Name: "handoff", Arguments: json.RawMessage(`{}`)}}}, {Text: "send"}}}, registry, LoopConfig{MaxSteps: 3, CallTimeout: time.Second, TotalTimeout: time.Second})
	_, err = loop.Run(ctx, loopInput(AgentSnapshot{OrgID: "org-a", AgentID: "a", Version: 1, AllowedTools: []string{"handoff"}}, "req", "go"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("takeover cancellation err=%v", err)
	}
}

func TestLoopSideEffectRetryUsesStableRequestID(t *testing.T) {
	tool := &scriptedTool{confirmed: true}
	for i := 0; i < 2; i++ {
		model := &scriptedModel{responses: []ModelResponse{{ToolCalls: []ToolCall{updateCall()}}, {Text: "Updated."}}}
		if _, err := runtimeLoop(t, model, tool, 3).Run(context.Background(), loopInput(runtimeSnapshot(), "same-request", "change")); err != nil {
			t.Fatal(err)
		}
	}
	if tool.runs != 2 || tool.effects != 1 {
		t.Fatalf("retry repeated side effect: runs=%d effects=%d", tool.runs, tool.effects)
	}
}

func lastToolState(outcomes []ToolOutcome, callID string) string {
	state := ""
	for _, outcome := range outcomes {
		if outcome.CallID == callID {
			state = outcome.State
		}
	}
	return state
}

type cancelTool struct{ cancel context.CancelFunc }

func (*cancelTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "handoff", InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)}
}
func (*cancelTool) Authorize(context.Context, ToolInvocation) error { return nil }
func (t *cancelTool) Run(ctx context.Context, _ ToolInvocation) (ToolResult, error) {
	t.cancel()
	<-ctx.Done()
	return ToolResult{}, ctx.Err()
}

type deadlineModel struct{}

func (*deadlineModel) Respond(ctx context.Context, _ []ModelMessage, _ []ToolDefinition) (ModelResponse, error) {
	<-ctx.Done()
	return ModelResponse{}, ctx.Err()
}

type scriptedHandoffTool struct{ scriptedTool }

func (*scriptedHandoffTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "handoff", InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)}
}
func (*scriptedHandoffTool) Authorize(context.Context, ToolInvocation) error { return nil }
func (t *scriptedHandoffTool) Run(context.Context, ToolInvocation) (ToolResult, error) {
	t.runs++
	return ToolResult{Confirmed: true, Handoff: true}, nil
}

func TestLoopConfirmedHandoffStopsWithHandoffDecision(t *testing.T) {
	model := &scriptedModel{responses: []ModelResponse{{ToolCalls: []ToolCall{{ID: "h1", Name: "handoff", Arguments: json.RawMessage(`{}`)}}}}}
	tool := &scriptedHandoffTool{}
	registry, err := NewToolRegistry(tool)
	if err != nil {
		t.Fatal(err)
	}
	loop, err := NewLoop(model, registry, LoopConfig{MaxSteps: 3, CallTimeout: time.Second, TotalTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := runtimeSnapshot()
	snapshot.AllowedTools = []string{"handoff"}
	result, err := loop.Run(context.Background(), loopInput(snapshot, "req", "need a person"))
	if err != nil || result.Decision != DecisionHandoff || result.Reply != "A teammate will follow up." || lastToolState(result.Evidence.Tools, "h1") != "confirmed" || model.calls != 1 {
		t.Fatalf("result=%+v model.calls=%d err=%v", result, model.calls, err)
	}
}

func mustRegistry(t *testing.T, tool Tool) *ToolRegistry {
	t.Helper()
	r, err := NewToolRegistry(tool)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
