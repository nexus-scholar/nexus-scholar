package ai

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// Kind names one stored model-provider profile. Gemini speaks the
// OpenAI-compatible wire format through its OpenAI endpoint, so it shares the
// openai_compatible adapter; only Anthropic needs a native adapter.
type Kind string

const (
	KindOpenAICompatible Kind = "openai_compatible"
	KindAnthropic        Kind = "anthropic"
	KindGemini           Kind = "gemini"
)

// connectionPriority is the documented resolution order. The first profile
// with both a model and a key wins; incomplete profiles are skipped.
var connectionPriority = []Kind{KindOpenAICompatible, KindAnthropic, KindGemini}

const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai/"

func defaultBaseURL(kind Kind) string {
	switch kind {
	case KindAnthropic:
		return defaultAnthropicBaseURL
	case KindGemini:
		return defaultGeminiBaseURL
	default:
		return defaultOpenAIBaseURL
	}
}

// ProfileSource is the settings surface the gateway needs. workspace.Store
// satisfies it without either package importing the other. ResolveAPIKey
// resolves a key stored-first with the environment as fallback; LLMBaseURL
// and LLMModel return "" when unset.
type ProfileSource interface {
	LLMBaseURL(ctx context.Context, provider string) (string, error)
	LLMModel(ctx context.Context, provider string) (string, error)
	ResolveAPIKey(ctx context.Context, provider string) (string, string)
}

// GatewayConfig wires the settings source and the HTTP client shared by the
// adapters.
type GatewayConfig struct {
	Profiles   ProfileSource
	HTTPClient *http.Client
}

// Gateway resolves the active stored profile on every call and routes to the
// matching adapter. Profiles are considered in the documented order
// openai_compatible, anthropic, gemini; the first with both a model and a key
// wins. It never caches a provider or a credential.
type Gateway struct {
	profiles ProfileSource
	client   *http.Client
}

func NewGateway(config GatewayConfig) *Gateway {
	client := config.HTTPClient
	if client == nil {
		client = newHTTPClient()
	}
	return &Gateway{profiles: config.Profiles, client: client}
}

// connection is one resolved profile. apiKey is unexported so a connection can
// be passed around without exposing the secret.
type connection struct {
	kind    Kind
	baseURL string
	model   string
	apiKey  string
}

type profileValues struct {
	baseURL string
	model   string
	apiKey  string
}

func (g *Gateway) readProfile(ctx context.Context, kind Kind) (profileValues, error) {
	if g.profiles == nil {
		return profileValues{}, nil
	}
	provider := string(kind)
	model, err := g.profiles.LLMModel(ctx, provider)
	if err != nil {
		return profileValues{}, err
	}
	baseURL, err := g.profiles.LLMBaseURL(ctx, provider)
	if err != nil {
		return profileValues{}, err
	}
	apiKey, _ := g.profiles.ResolveAPIKey(ctx, provider)
	return profileValues{
		baseURL: strings.TrimSpace(baseURL),
		model:   strings.TrimSpace(model),
		apiKey:  strings.TrimSpace(apiKey),
	}, nil
}

// resolve reads the three profiles in priority order and returns the first
// one with both a model and a key. The reason is empty on success and is a
// short, secret-free explanation otherwise.
func (g *Gateway) resolve(ctx context.Context) (connection, string, error) {
	incomplete := ""
	for _, kind := range connectionPriority {
		profile, err := g.readProfile(ctx, kind)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				failure := transportError("", ctx, ctxErr)
				return connection{}, failure.Message, failure
			}
			reason := "the model settings could not be read"
			return connection{}, reason, &Error{Code: CodeNotConfigured, Message: reason, cause: err}
		}
		if profile.model != "" && profile.apiKey != "" {
			baseURL := profile.baseURL
			if baseURL == "" {
				baseURL = defaultBaseURL(kind)
			}
			return connection{kind: kind, baseURL: baseURL, model: profile.model, apiKey: profile.apiKey}, "", nil
		}
		if incomplete == "" && (profile.model != "" || profile.apiKey != "") {
			if profile.model == "" {
				incomplete = fmt.Sprintf("%s is configured without a model", kind)
			} else {
				incomplete = fmt.Sprintf("%s is configured without an API key", kind)
			}
		}
	}
	reason := "no model provider is configured"
	if incomplete != "" {
		reason = incomplete
	}
	return connection{}, reason, &Error{Code: CodeNotConfigured, Message: reason}
}

// Available reports whether a stored profile can serve requests. The reason
// is empty when true and a short explanation otherwise.
func (g *Gateway) Available(ctx context.Context) (bool, string) {
	_, reason, err := g.resolve(ctx)
	return err == nil, reason
}

// Resolve returns the adapter for the active stored profile. Callers that only
// need availability should use Available.
func (g *Gateway) Resolve(ctx context.Context) (Provider, error) {
	resolved, _, err := g.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return g.adapter(resolved), nil
}

func (g *Gateway) adapter(resolved connection) Provider {
	if resolved.kind == KindAnthropic {
		return NewAnthropic(AnthropicConfig{
			BaseURL:    resolved.baseURL,
			Model:      resolved.model,
			APIKey:     resolved.apiKey,
			HTTPClient: g.client,
		})
	}
	return NewOpenAICompatible(OpenAICompatibleConfig{
		Name:       string(resolved.kind),
		BaseURL:    resolved.baseURL,
		Model:      resolved.model,
		APIKey:     resolved.apiKey,
		HTTPClient: g.client,
	})
}

// Complete resolves the active profile and sends one request. Every failure,
// including no usable profile, is a typed *Error.
func (g *Gateway) Complete(ctx context.Context, request Request) (Response, error) {
	provider, err := g.Resolve(ctx)
	if err != nil {
		return Response{}, err
	}
	return provider.Complete(ctx, request)
}
