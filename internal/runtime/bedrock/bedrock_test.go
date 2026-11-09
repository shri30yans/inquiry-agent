package bedrock

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/document"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

// scripted answers each call from outs in order and records every input.
type scripted struct {
	calls []*bedrockruntime.ConverseInput
	outs  []*bedrockruntime.ConverseOutput
	got   *bedrockruntime.ConverseInput // the most recent call
	out   *bedrockruntime.ConverseOutput
}

func (s *scripted) Converse(_ context.Context, in *bedrockruntime.ConverseInput, _ ...func(*bedrockruntime.Options)) (*bedrockruntime.ConverseOutput, error) {
	s.calls = append(s.calls, in)
	s.got = in
	if len(s.outs) > 0 {
		out := s.outs[0]
		s.outs = s.outs[1:]
		return out, nil
	}
	return s.out, nil
}

func text(value string) *bedrockruntime.ConverseOutput {
	return reply(&types.ContentBlockMemberText{Value: value})
}

func reply(blocks ...types.ContentBlock) *bedrockruntime.ConverseOutput {
	return &bedrockruntime.ConverseOutput{Output: &types.ConverseOutputMemberMessage{Value: types.Message{Role: types.ConversationRoleAssistant, Content: blocks}}}
}

func newTestModel(t *testing.T, client converser) *model {
	t.Helper()
	m, err := newModel(client, config.LLM{Model: "test-model", MaxInputTokens: 20000, MaxOutputTokens: 500})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRespondReturnsToolCallsWithArguments(t *testing.T) {
	client := &scripted{out: reply(&types.ContentBlockMemberToolUse{Value: types.ToolUseBlock{ToolUseId: aws.String("t1"), Name: aws.String("knowledge_search"), Input: document.NewLazyDocument(map[string]any{"query": "hours"})}})}
	defs := []runtime.ToolDefinition{{Name: "knowledge_search", Description: "search", InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}}}`)}}
	got, err := newTestModel(t, client).Respond(context.Background(), []runtime.ModelMessage{{Role: "user", Content: "hi"}}, defs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.ToolCalls) != 1 || got.ToolCalls[0].ID != "t1" || string(got.ToolCalls[0].Arguments) != `{"query":"hours"}` {
		t.Fatalf("tool calls = %+v", got.ToolCalls)
	}
	if client.got.ToolConfig == nil || len(client.got.ToolConfig.Tools) != 1 {
		t.Fatal("tool definitions were not sent")
	}
	if system := client.got.System[0].(*types.SystemContentBlockMemberText).Value; system != runtime.RuntimeReplyPolicy {
		t.Fatalf("system prompt = %q", system)
	}
	if client.got.OutputConfig != nil {
		t.Fatal("a tool turn must not be schema-constrained, or models skip the tool")
	}
}

func TestToolResultsFromOneTurnShareOneUserMessage(t *testing.T) {
	messages := []runtime.ModelMessage{
		{Role: "user", Content: "question"},
		{Role: "assistant", ToolCalls: []runtime.ToolCall{{ID: "a", Name: "x", Arguments: json.RawMessage(`{}`)}, {ID: "b", Name: "y", Arguments: json.RawMessage(`{}`)}}},
		{Role: "tool", ToolCallID: "a", Content: "ra"},
		{Role: "tool", ToolCallID: "b", Content: "rb"},
	}
	converted, err := convertMessages(messages)
	if err != nil {
		t.Fatal(err)
	}
	if len(converted) != 3 || converted[2].Role != types.ConversationRoleUser || len(converted[2].Content) != 2 {
		t.Fatalf("converted = %d messages, last has %d blocks", len(converted), len(converted[len(converted)-1].Content))
	}
}

const validJSONReply = `{"reply_intent":"answer","segments":[{"kind":"courtesy","text":"Hi.","entry_id":"","quote":""}],"category":"c","confidence":1,"rationale":"r","unanswered_questions":[]}`

var searchTool = []runtime.ToolDefinition{{Name: "knowledge_search", Description: "search", InputSchema: json.RawMessage(`{"type":"object"}`)}}

func TestAValidFinalReplyNeedsOnlyOneCall(t *testing.T) {
	client := &scripted{outs: []*bedrockruntime.ConverseOutput{text("```json\n" + validJSONReply + "\n```")}}
	got, err := newTestModel(t, client).Respond(context.Background(), []runtime.ModelMessage{{Role: "user", Content: "hi"}}, searchTool)
	if err != nil {
		t.Fatal(err)
	}
	if len(client.calls) != 1 || got.Text != validJSONReply {
		t.Fatalf("calls = %d, text = %q", len(client.calls), got.Text)
	}
}

func TestAnUnstructuredFinalAnswerIsReissuedUnderTheEnforcedSchema(t *testing.T) {
	client := &scripted{outs: []*bedrockruntime.ConverseOutput{text("I can't help with that request."), text(validJSONReply)}}
	got, err := newTestModel(t, client).Respond(context.Background(), []runtime.ModelMessage{{Role: "user", Content: "hi"}}, searchTool)
	if err != nil {
		t.Fatal(err)
	}
	if len(client.calls) != 2 || got.Text != validJSONReply {
		t.Fatalf("calls = %d, text = %q", len(client.calls), got.Text)
	}
	second := client.calls[1]
	if second.ToolConfig != nil {
		t.Fatal("the constrained call must not offer tools")
	}
	format := second.OutputConfig.TextFormat
	if format.Type != types.OutputFormatTypeJsonSchema || aws.ToString(format.Structure.(*types.OutputFormatStructureMemberJsonSchema).Value.Schema) != runtime.ReplySchema {
		t.Fatalf("output config = %+v", format)
	}
	if n := len(second.Messages); n != 3 || second.Messages[1].Role != types.ConversationRoleAssistant || second.Messages[2].Role != types.ConversationRoleUser {
		t.Fatalf("the draft answer must be restated under the schema, got %d messages", n)
	}
}

func TestTheEnforcedCallRestatesEarlierToolBlocksAsTextBecauseItOffersNoTools(t *testing.T) {
	client := &scripted{outs: []*bedrockruntime.ConverseOutput{text("not structured"), text(validJSONReply)}}
	history := []runtime.ModelMessage{
		{Role: "user", Content: "question"},
		{Role: "assistant", ToolCalls: []runtime.ToolCall{{ID: "a", Name: "knowledge_search", Arguments: json.RawMessage(`{"query":"hours"}`)}}},
		{Role: "tool", ToolCallID: "a", Content: "We open at 9."},
	}
	if _, err := newTestModel(t, client).Respond(context.Background(), history, searchTool); err != nil {
		t.Fatal(err)
	}
	second := client.calls[1]
	if second.ToolConfig != nil {
		t.Fatal("the enforced call must not offer tools")
	}
	for _, message := range second.Messages {
		for _, block := range message.Content {
			switch block.(type) {
			case *types.ContentBlockMemberToolUse, *types.ContentBlockMemberToolResult:
				t.Fatal("tool blocks cannot be sent without a tool configuration; they must be restated as text")
			}
		}
	}
	joined := ""
	for _, message := range second.Messages {
		for _, block := range message.Content {
			if value, ok := block.(*types.ContentBlockMemberText); ok {
				joined += value.Value + "\n"
			}
		}
	}
	if !strings.Contains(joined, "[tool call] knowledge_search") || !strings.Contains(joined, "[tool result] We open at 9.") {
		t.Fatalf("what the tools returned was lost: %q", joined)
	}
}

func TestWithoutToolsTheSchemaIsEnforcedOnTheOnlyCall(t *testing.T) {
	client := &scripted{outs: []*bedrockruntime.ConverseOutput{text(validJSONReply)}}
	if _, err := newTestModel(t, client).Respond(context.Background(), []runtime.ModelMessage{{Role: "user", Content: "hi"}}, nil); err != nil {
		t.Fatal(err)
	}
	if len(client.calls) != 1 || client.calls[0].OutputConfig == nil || client.calls[0].ToolConfig != nil {
		t.Fatalf("calls = %d", len(client.calls))
	}
}

func TestLeadingSystemMessageReplacesTheAgentPolicy(t *testing.T) {
	client := &scripted{out: reply(&types.ContentBlockMemberText{Value: "{}"})}
	_, err := newTestModel(t, client).Respond(context.Background(), []runtime.ModelMessage{{Role: "system", Content: "custom policy"}, {Role: "user", Content: "go"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if system := client.got.System[0].(*types.SystemContentBlockMemberText).Value; !strings.HasPrefix(system, "custom policy") || strings.Contains(system, "support agent") {
		t.Fatalf("system prompt = %q", system)
	}
	if len(client.got.Messages) != 1 {
		t.Fatalf("system message leaked into the conversation: %d messages", len(client.got.Messages))
	}
	if client.got.OutputConfig != nil {
		t.Fatal("a custom prompt without its own schema must not be forced into the Agent reply schema")
	}
}

func TestOversizedInputIsRejectedBeforeTheCall(t *testing.T) {
	client := &scripted{out: reply()}
	m, err := newModel(client, config.LLM{Model: "m", MaxInputTokens: 300, MaxOutputTokens: 10})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Respond(context.Background(), []runtime.ModelMessage{{Role: "user", Content: strings.Repeat("x", 1000)}}, nil); err == nil || client.got != nil {
		t.Fatalf("err = %v, called = %v", err, client.got != nil)
	}
}
