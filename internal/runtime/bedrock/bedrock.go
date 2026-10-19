// Package bedrock adapts the Amazon Bedrock Converse API to runtime.Model.
//
// Authentication is the standard AWS credential chain (environment, shared
// config, SSO or `aws login`), so no secret passes through Inquiry's own
// configuration.
package bedrock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/document"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

// converser is the one Bedrock call used, so tests can script it.
type converser interface {
	Converse(ctx context.Context, in *bedrockruntime.ConverseInput, opts ...func(*bedrockruntime.Options)) (*bedrockruntime.ConverseOutput, error)
}

type model struct {
	client          converser
	modelID         string
	maxInputTokens  int
	maxOutputTokens int32
}

// New builds a Bedrock model using the AWS default credential chain in the configured region.
func New(ctx context.Context, settings config.LLM) (runtime.Model, error) {
	if settings.Region == "" {
		return nil, errors.New("bedrock: region is required (BEDROCK_REGION or AWS_REGION)")
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(settings.Region))
	if err != nil {
		return nil, fmt.Errorf("bedrock: load AWS configuration: %w", err)
	}
	if _, err := cfg.Credentials.Retrieve(ctx); err != nil {
		return nil, fmt.Errorf("bedrock: no usable AWS credentials (run `aws login` or `aws sso login`): %w", err)
	}
	return newModel(bedrockruntime.NewFromConfig(cfg), settings)
}

func newModel(client converser, settings config.LLM) (*model, error) {
	if strings.TrimSpace(settings.Model) == "" || settings.MaxInputTokens <= 0 || settings.MaxOutputTokens <= 0 {
		return nil, errors.New("bedrock: model and token limits must be configured")
	}
	return &model{client: client, modelID: settings.Model, maxInputTokens: settings.MaxInputTokens, maxOutputTokens: int32(settings.MaxOutputTokens)}, nil
}

// Respond runs one model turn. Tool turns are left unconstrained because a
// schema stops most models from calling tools at all. The final answer is
// different: if it is not already a valid reply object, a second call asks for
// it again with the schema enforced and no tools, so the structure is
// guaranteed by the API and never depends on the model obeying the prompt.
func (m *model) Respond(ctx context.Context, messages []runtime.ModelMessage, definitions []runtime.ToolDefinition) (runtime.ModelResponse, error) {
	system, schema, rest := splitSystem(messages)
	converted, err := convertMessages(rest)
	if err != nil {
		return runtime.ModelResponse{}, err
	}
	if size := runtime.InputTokenUpperBound(mustJSON(converted)); size > m.maxInputTokens {
		return runtime.ModelResponse{}, fmt.Errorf("llm: model input needs at most %d tokens by the UTF-8 byte bound; configured budget is %d", size, m.maxInputTokens)
	}
	input := m.input(system, converted)
	if len(definitions) > 0 {
		if input.ToolConfig, err = toolConfig(definitions); err != nil {
			return runtime.ModelResponse{}, err
		}
		response, err := m.call(ctx, input)
		if err != nil || len(response.ToolCalls) > 0 || schema == "" || conforms(schema, response.Text) {
			return response, err
		}
		return m.finalize(ctx, system, schema, converted, response.Text)
	}
	if schema == "" {
		return m.call(ctx, input)
	}
	return m.finalize(ctx, system, schema, converted, "")
}

// finalize asks for the final reply with the schema enforced. draft, when not
// empty, is the model's own unstructured answer, which it is asked to restate.
func (m *model) finalize(ctx context.Context, system, schema string, converted []types.Message, draft string) (runtime.ModelResponse, error) {
	// This call offers no tools, and Bedrock rejects tool blocks without a tool
	// configuration, so the earlier tool exchange is restated as plain text.
	converted = flattenToolBlocks(converted)
	if strings.TrimSpace(draft) != "" {
		converted = append(converted, types.Message{Role: types.ConversationRoleAssistant, Content: []types.ContentBlock{&types.ContentBlockMemberText{Value: draft}}})
	}
	converted = appendUser(converted, "Give your final answer now.")
	input := m.input(system, converted)
	input.OutputConfig = &types.OutputConfig{TextFormat: &types.OutputFormat{
		Type:      types.OutputFormatTypeJsonSchema,
		Structure: &types.OutputFormatStructureMemberJsonSchema{Value: types.JsonSchemaDefinition{Name: aws.String("agent_reply"), Description: aws.String("The final reply"), Schema: aws.String(schema)}},
	}}
	return m.call(ctx, input)
}

func (m *model) input(system string, messages []types.Message) *bedrockruntime.ConverseInput {
	return &bedrockruntime.ConverseInput{
		ModelId:         aws.String(m.modelID),
		Messages:        messages,
		System:          []types.SystemContentBlock{&types.SystemContentBlockMemberText{Value: system}},
		InferenceConfig: &types.InferenceConfiguration{MaxTokens: aws.Int32(m.maxOutputTokens), Temperature: aws.Float32(0.2)},
	}
}

func (m *model) call(ctx context.Context, input *bedrockruntime.ConverseInput) (runtime.ModelResponse, error) {
	out, err := m.client.Converse(ctx, input)
	if err != nil {
		return runtime.ModelResponse{}, fmt.Errorf("llm: bedrock converse failed: %s", secrets.Redact(err.Error()))
	}
	return parseOutput(out)
}

// flattenToolBlocks restates tool calls and tool results as text, keeping the
// alternating roles and everything the model learned from the tools.
func flattenToolBlocks(messages []types.Message) []types.Message {
	flattened := make([]types.Message, 0, len(messages))
	for _, message := range messages {
		blocks := make([]types.ContentBlock, 0, len(message.Content))
		for _, block := range message.Content {
			switch value := block.(type) {
			case *types.ContentBlockMemberToolUse:
				arguments, _ := value.Value.Input.MarshalSmithyDocument()
				blocks = append(blocks, &types.ContentBlockMemberText{Value: fmt.Sprintf("[tool call] %s %s", aws.ToString(value.Value.Name), arguments)})
			case *types.ContentBlockMemberToolResult:
				var result strings.Builder
				for _, part := range value.Value.Content {
					if text, ok := part.(*types.ToolResultContentBlockMemberText); ok {
						result.WriteString(text.Value)
					}
				}
				blocks = append(blocks, &types.ContentBlockMemberText{Value: "[tool result] " + result.String()})
			default:
				blocks = append(blocks, block)
			}
		}
		flattened = append(flattened, types.Message{Role: message.Role, Content: blocks})
	}
	return flattened
}

// appendUser adds a user turn, merging into a trailing user turn because
// Converse requires alternating roles.
func appendUser(messages []types.Message, text string) []types.Message {
	block := &types.ContentBlockMemberText{Value: text}
	if n := len(messages); n > 0 && messages[n-1].Role == types.ConversationRoleUser {
		messages[n-1].Content = append(messages[n-1].Content, block)
		return messages
	}
	return append(messages, types.Message{Role: types.ConversationRoleUser, Content: []types.ContentBlock{block}})
}

// conforms reports whether text already satisfies the schema, which lets the
// common case finish in one call. It is judged against the real schema, never
// by whether the text merely parses.
func conforms(schema, text string) bool {
	return runtime.ConformsToSchema(schema, []byte(extractJSON(text))) == nil
}

// splitSystem separates an optional leading system message, which replaces the
// default Agent reply policy for single-shot callers such as workflow drafting.
func splitSystem(messages []runtime.ModelMessage) (system, schema string, rest []runtime.ModelMessage) {
	if len(messages) > 0 && messages[0].Role == "system" {
		return messages[0].Content, messages[0].Schema, messages[1:]
	}
	return runtime.RuntimeReplyPolicy, runtime.ReplySchema, messages
}

// convertMessages maps loop messages to Converse's strictly alternating
// user/assistant turns. Tool results from one assistant turn must share one
// user message, so consecutive same-role content is merged.
func convertMessages(messages []runtime.ModelMessage) ([]types.Message, error) {
	var out []types.Message
	add := func(role types.ConversationRole, blocks ...types.ContentBlock) {
		if n := len(out); n > 0 && out[n-1].Role == role {
			out[n-1].Content = append(out[n-1].Content, blocks...)
			return
		}
		out = append(out, types.Message{Role: role, Content: blocks})
	}
	for _, message := range messages {
		switch message.Role {
		case "user":
			add(types.ConversationRoleUser, &types.ContentBlockMemberText{Value: message.Content})
		case "assistant":
			var blocks []types.ContentBlock
			if strings.TrimSpace(message.Content) != "" {
				blocks = append(blocks, &types.ContentBlockMemberText{Value: message.Content})
			}
			for _, call := range message.ToolCalls {
				var args any = map[string]any{}
				if len(call.Arguments) > 0 {
					if err := json.Unmarshal(call.Arguments, &args); err != nil {
						return nil, fmt.Errorf("bedrock: tool call %q has invalid arguments: %w", call.Name, err)
					}
				}
				blocks = append(blocks, &types.ContentBlockMemberToolUse{Value: types.ToolUseBlock{ToolUseId: aws.String(call.ID), Name: aws.String(call.Name), Input: document.NewLazyDocument(args)}})
			}
			if len(blocks) == 0 {
				return nil, errors.New("bedrock: assistant message has neither text nor tool calls")
			}
			add(types.ConversationRoleAssistant, blocks...)
		case "tool":
			add(types.ConversationRoleUser, &types.ContentBlockMemberToolResult{Value: types.ToolResultBlock{
				ToolUseId: aws.String(message.ToolCallID),
				Content:   []types.ToolResultContentBlock{&types.ToolResultContentBlockMemberText{Value: message.Content}},
			}})
		default:
			return nil, fmt.Errorf("bedrock: unsupported message role %q", message.Role)
		}
	}
	return out, nil
}

func toolConfig(definitions []runtime.ToolDefinition) (*types.ToolConfiguration, error) {
	tools := make([]types.Tool, 0, len(definitions))
	for _, definition := range definitions {
		// The schema must reach Bedrock as a JSON object, not as raw bytes.
		var schema map[string]any
		if err := json.Unmarshal(definition.InputSchema, &schema); err != nil {
			return nil, fmt.Errorf("bedrock: tool %q has an invalid input schema: %w", definition.Name, err)
		}
		tools = append(tools, &types.ToolMemberToolSpec{Value: types.ToolSpecification{
			Name:        aws.String(definition.Name),
			Description: aws.String(definition.Description),
			InputSchema: &types.ToolInputSchemaMemberJson{Value: document.NewLazyDocument(schema)},
		}})
	}
	return &types.ToolConfiguration{Tools: tools}, nil
}

func parseOutput(out *bedrockruntime.ConverseOutput) (runtime.ModelResponse, error) {
	message, ok := out.Output.(*types.ConverseOutputMemberMessage)
	if !ok {
		return runtime.ModelResponse{}, errors.New("llm: bedrock returned no message")
	}
	var response runtime.ModelResponse
	var text strings.Builder
	for _, block := range message.Value.Content {
		switch value := block.(type) {
		case *types.ContentBlockMemberText:
			text.WriteString(value.Value)
		case *types.ContentBlockMemberToolUse:
			arguments, err := value.Value.Input.MarshalSmithyDocument()
			if err != nil {
				return runtime.ModelResponse{}, fmt.Errorf("llm: bedrock tool arguments: %w", err)
			}
			response.ToolCalls = append(response.ToolCalls, runtime.ToolCall{ID: aws.ToString(value.Value.ToolUseId), Name: aws.ToString(value.Value.Name), Arguments: arguments})
		}
	}
	if len(response.ToolCalls) > 0 {
		response.Text = strings.TrimSpace(text.String())
		return response, nil
	}
	response.Text = extractJSON(text.String())
	return response, nil
}

// extractJSON returns the outermost JSON object in text, so a reply the model
// wrapped in a code fence is still recognised as already valid. Text without an
// object is returned unchanged.
func extractJSON(text string) string {
	text = strings.TrimSpace(text)
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return text
	}
	return text[start : end+1]
}

func mustJSON(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return raw
}

var _ runtime.Model = (*model)(nil)
