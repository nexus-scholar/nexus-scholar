package assistance

import (
	"context"
	"errors"

	"app/internal/ai"
	"app/internal/inception"
)

// MaxCompletionTokens bounds one assistance completion. The contract output is
// at most a few thousand tokens, so this leaves headroom without an unbounded
// request; it stays below ai.MaxTokensLimit.
const MaxCompletionTokens = 4_096

// ErrDraftContextRequired reports a Generate call that has no saved draft to
// render. The workspace store calls GenerateWithDraft with the run's pinned
// revision; a plain Generate cannot invent draft values.
var ErrDraftContextRequired = errors.New("assistance draft context required")

// GatewayProvider runs assistance through the AI gateway. It resolves the
// active connection on every call (the gateway caches neither providers nor
// credentials) and never falls back to deterministic output: with no usable
// connection the run fails with the gateway's typed not_configured error.
type GatewayProvider struct {
	gateway *ai.Gateway
}

func NewGatewayProvider(gateway *ai.Gateway) *GatewayProvider {
	return &GatewayProvider{gateway: gateway}
}

// Name is the resolved adapter name for run provenance. When no connection is
// usable it reports the stable gateway label; Generate carries the real error.
func (p *GatewayProvider) Name() string {
	name, _ := p.identity()
	return name
}

// Model is the resolved model for run provenance, or "unconfigured" until a
// connection exists.
func (p *GatewayProvider) Model() string {
	_, model := p.identity()
	return model
}

func (p *GatewayProvider) PromptVersion() string { return PromptVersion }

func (p *GatewayProvider) identity() (string, string) {
	provider, err := p.gateway.Resolve(context.Background())
	if err != nil {
		return "ai-gateway", "unconfigured"
	}
	return provider.Name(), provider.Model()
}

// Generate satisfies Provider for callers that hold only the request. The
// prompt renders the saved draft's current values, so it refuses rather than
// sending fabricated context; the workspace store uses GenerateWithDraft.
func (p *GatewayProvider) Generate(context.Context, inception.AssistanceRequest) ([]byte, error) {
	return nil, ErrDraftContextRequired
}

// GenerateWithDraft renders the prompt from the request and the pinned draft
// revision, sends it through the gateway in JSON mode, and returns the model's
// text verbatim. The workspace store is the ingest boundary that caps and
// validates it.
func (p *GatewayProvider) GenerateWithDraft(ctx context.Context, request inception.AssistanceRequest, draft DraftContext) ([]byte, error) {
	prompt, err := BuildPrompt(request, draft)
	if err != nil {
		return nil, err
	}
	response, err := p.gateway.Complete(ctx, ai.Request{
		Messages:  []ai.Message{{Role: ai.RoleUser, Content: prompt.Text}},
		JSONMode:  true,
		MaxTokens: MaxCompletionTokens,
	})
	if err != nil {
		return nil, err
	}
	return []byte(response.Text), nil
}

// ContextualProvider is an optional extension of Provider for providers that
// render a prompt from the saved draft as well as the structured request. The
// workspace store supplies the run's pinned revision; providers that only need
// the request keep using Generate.
type ContextualProvider interface {
	Provider
	GenerateWithDraft(ctx context.Context, req inception.AssistanceRequest, draft DraftContext) ([]byte, error)
}
