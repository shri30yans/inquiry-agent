package app

import (
	"context"
	"fmt"

	"github.com/zyphrlabs/inquiry-agent/internal/agents"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime/bedrock"
	"github.com/zyphrlabs/inquiry-agent/internal/runtime/openai"
)

// NewModel builds the one model backend every Agent and drafting feature uses,
// chosen by LLM_PROVIDER. It returns nil, nil when no backend is configured.
func NewModel(ctx context.Context, settings config.LLM) (runtime.Model, error) {
	if !settings.Configured() {
		return nil, nil
	}
	switch settings.Provider {
	case config.ProviderBedrock:
		return bedrock.New(ctx, settings)
	case config.ProviderOpenAI:
		return openai.NewOpenAIModel(settings)
	default:
		return nil, fmt.Errorf("app: unsupported LLM provider %q", settings.Provider)
	}
}

// NewClaimVerifier builds the second check on every reply's facts. It uses the
// configured verifier model, or the reply model when none is configured.
func NewClaimVerifier(ctx context.Context, settings config.LLM, primary runtime.Model) (agents.ClaimVerifier, error) {
	model := primary
	if settings.VerifierModel != "" {
		settings.Model = settings.VerifierModel
		var err error
		if model, err = NewModel(ctx, settings); err != nil {
			return nil, fmt.Errorf("app: initialize verifier model: %w", err)
		}
	}
	return agents.NewModelVerifier(model)
}
