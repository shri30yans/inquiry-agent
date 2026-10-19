package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/secrets"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

const maxModelResponseBytes = 1 << 20

type openAIModel struct {
	apiKey          string
	model           string
	url             string
	maxInputTokens  int
	maxOutputTokens int
	client          *http.Client
}

type completionRequest struct {
	Model          string              `json:"model"`
	Messages       []completionMessage `json:"messages"`
	Temperature    float64             `json:"temperature"`
	MaxTokens      int                 `json:"max_tokens"`
	ResponseFormat responseFormat      `json:"response_format"`
	Tools          []openAITool        `json:"tools,omitempty"`
	ToolChoice     string              `json:"tool_choice,omitempty"`
}

type completionMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
}

type openAITool struct {
	Type     string         `json:"type"`
	Function openAIFunction `json:"function"`
}
type openAIFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}
type openAIToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type completionResponse struct {
	Choices []struct {
		Message struct {
			Content   string           `json:"content"`
			ToolCalls []openAIToolCall `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
}

// Respond is the provider adapter for the provider-neutral assistant tool loop.
func (m *openAIModel) Respond(ctx context.Context, messages []runtime.ModelMessage, definitions []runtime.ToolDefinition) (runtime.ModelResponse, error) {
	input := make([]completionMessage, 0, len(messages)+1)
	system := runtime.RuntimeReplyPolicy
	if len(messages) > 0 && messages[0].Role == "system" {
		// A leading system message replaces the default Agent reply policy.
		system, messages = messages[0].Content, messages[1:]
	}
	input = append(input, completionMessage{Role: "system", Content: system})
	for _, message := range messages {
		converted := completionMessage{Role: message.Role, Content: message.Content, ToolCallID: message.ToolCallID}
		for _, call := range message.ToolCalls {
			converted.ToolCalls = append(converted.ToolCalls, openAIToolCall{ID: call.ID, Type: "function", Function: struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			}{call.Name, string(call.Arguments)}})
		}
		input = append(input, converted)
	}
	request := completionRequest{Model: m.model, Messages: input, Temperature: 0.2, MaxTokens: m.maxOutputTokens}
	for _, definition := range definitions {
		request.Tools = append(request.Tools, openAITool{Type: "function", Function: openAIFunction{Name: definition.Name, Description: definition.Description, Parameters: definition.InputSchema}})
	}
	if len(request.Tools) > 0 {
		request.ToolChoice = "auto"
	}
	request.ResponseFormat = responseFormat{Type: "json_object"}
	body, err := json.Marshal(request)
	if err != nil {
		return runtime.ModelResponse{}, err
	}
	if len(body) > m.maxInputTokens {
		return runtime.ModelResponse{}, fmt.Errorf("llm: model input needs at most %d tokens by the UTF-8 byte bound; configured budget is %d", len(body), m.maxInputTokens)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.url, bytes.NewReader(body))
	if err != nil {
		return runtime.ModelResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+m.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return runtime.ModelResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxModelResponseBytes+1))
	if err != nil {
		return runtime.ModelResponse{}, err
	}
	if len(data) > maxModelResponseBytes {
		return runtime.ModelResponse{}, errors.New("llm: model response exceeded the one-megabyte limit")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return runtime.ModelResponse{}, fmt.Errorf("llm: model returned HTTP %d: %s", resp.StatusCode, secrets.Redact(string(data)))
	}
	var envelope completionResponse
	if err := json.Unmarshal(data, &envelope); err != nil {
		return runtime.ModelResponse{}, err
	}
	if len(envelope.Choices) != 1 {
		return runtime.ModelResponse{}, errors.New("llm: model returned no single choice")
	}
	out := runtime.ModelResponse{Text: envelope.Choices[0].Message.Content}
	for _, call := range envelope.Choices[0].Message.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, runtime.ToolCall{ID: call.ID, Name: call.Function.Name, Arguments: json.RawMessage(call.Function.Arguments)})
	}
	return out, nil
}

// NewOpenAIModel constructs a bounded OpenAI-compatible completion client.
// Configuration defaults belong to config.Load; this constructor rejects
// incomplete settings rather than quietly selecting a different model.
func NewOpenAIModel(settings config.LLM) (*openAIModel, error) {
	base, err := url.Parse(strings.TrimSpace(settings.BaseURL))
	if err != nil || base.Scheme == "" || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") {
		return nil, errors.New("llm: OPENAI_BASE_URL must be an absolute HTTP URL")
	}
	if strings.TrimSpace(settings.APIKey) == "" {
		return nil, errors.New("llm: OPENAI_API_KEY is required")
	}
	if strings.TrimSpace(settings.Model) == "" || settings.Timeout <= 0 || settings.MaxInputTokens <= 0 || settings.MaxOutputTokens <= 0 {
		return nil, errors.New("llm: model, timeout and token limits must be configured")
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/chat/completions"
	return &openAIModel{
		apiKey:          settings.APIKey,
		model:           settings.Model,
		url:             base.String(),
		maxInputTokens:  settings.MaxInputTokens,
		maxOutputTokens: settings.MaxOutputTokens,
		client:          &http.Client{Timeout: settings.Timeout},
	}, nil
}

var _ runtime.Model = (*openAIModel)(nil)
