package agents

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
)

type scriptedModel struct {
	text     string
	err      error
	messages []runtime.ModelMessage
}

func (m *scriptedModel) Respond(_ context.Context, messages []runtime.ModelMessage, _ []runtime.ToolDefinition) (runtime.ModelResponse, error) {
	m.messages = messages
	return runtime.ModelResponse{Text: m.text}, m.err
}

var oneClaim = []VerifyClaim{{Index: 2, Claim: "We open at nine.", Quote: "We open at 9."}}

func TestVerifierSendsItsOwnPolicyAndSchemaAndReadsEveryVerdict(t *testing.T) {
	model := &scriptedModel{text: `{"results":[{"index":2,"supported":true,"makes_commitment":false,"note":""}]}`}
	verifier, err := NewModelVerifier(model)
	if err != nil {
		t.Fatal(err)
	}
	got, err := verifier.Verify(context.Background(), "When do you open?", oneClaim)
	if err != nil || len(got.Results) != 1 || !got.Results[0].Supported {
		t.Fatalf("verification = %+v, err = %v", got, err)
	}
	first := model.messages[0]
	if first.Role != "system" || first.Content != verifierPolicy || first.Schema != verifierSchema {
		t.Fatalf("the verifier must run under its own policy and schema, got %+v", first)
	}
	if !strings.Contains(model.messages[1].Content, "When do you open?") {
		t.Fatalf("the customer's message was not passed: %q", model.messages[1].Content)
	}
}

func TestAVerifierThatSkipsInventsOrRepeatsAClaimIsAnError(t *testing.T) {
	for name, text := range map[string]string{
		"skips":    `{"results":[]}`,
		"invents":  `{"results":[{"index":2,"supported":true,"makes_commitment":false,"note":""},{"index":9,"supported":true,"makes_commitment":false,"note":""}]}`,
		"repeats":  `{"results":[{"index":2,"supported":true,"makes_commitment":false,"note":""},{"index":2,"supported":true,"makes_commitment":false,"note":""}]}`,
		"not json": `I think it is fine.`,
	} {
		t.Run(name, func(t *testing.T) {
			verifier, _ := NewModelVerifier(&scriptedModel{text: text})
			if _, err := verifier.Verify(context.Background(), "q", oneClaim); err == nil {
				t.Fatal("a verification that cannot be trusted was accepted")
			}
		})
	}
	failing, _ := NewModelVerifier(&scriptedModel{err: errors.New("throttled")})
	if _, err := failing.Verify(context.Background(), "q", oneClaim); err == nil {
		t.Fatal("a failed model call was not reported")
	}
}
