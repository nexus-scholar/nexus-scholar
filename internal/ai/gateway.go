package ai

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Kind names the wire family of one stored model connection. Gemini speaks the
// OpenAI-compatible wire format through its OpenAI endpoint, so it shares the
// openai_compatible adapter; only Anthropic needs a native adapter.
type Kind string

const (
	KindOpenAICompatible Kind = "openai_compatible"
	KindAnthropic        Kind = "anthropic"
	KindGemini           Kind = "gemini"
)

// KnownKind reports whether kind is one of the supported wire families.
func KnownKind(kind Kind) bool {
	switch kind {
	case KindOpenAICompatible, KindAnthropic, KindGemini:
		return true
	}
	return false
}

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

// DefaultBaseURL is the built-in endpoint for a wire family.
func DefaultBaseURL(kind Kind) string { return defaultBaseURL(kind) }

// EnvironmentKey is the per-kind environment fallback for a connection with no
// stored key. It names the variable, never a value.
func EnvironmentKey(kind Kind) string {
	switch kind {
	case KindAnthropic:
		return "ANTHROPIC_API_KEY"
	case KindGemini:
		return "GEMINI_API_KEY"
	default:
		return "OPENAI_API_KEY"
	}
}

// Connection is one stored model connection without its secret.
type Connection struct {
	ID      string
	Name    string
	Kind    Kind
	BaseURL string
	Model   string
}

// ConnectionSource is the settings surface the gateway needs. workspace.Store
// satisfies it; the gateway never imports workspace. AIConnections returns the
// saved connections in display order plus the active id;
// ResolveConnectionAPIKey resolves a key stored-first with the environment as
// fallback and returns its source ("stored", "environment" or "none").
type ConnectionSource interface {
	AIConnections(ctx context.Context) ([]Connection, string, error)
	ResolveConnectionAPIKey(ctx context.Context, connectionID string) (string, string)
}

// GatewayConfig wires the connection source and the HTTP client shared by the
// adapters.
type GatewayConfig struct {
	Connections ConnectionSource
	HTTPClient  *http.Client
}

// Gateway resolves the active connection on every call and routes to the
// matching adapter. It never caches a provider or a credential.
type Gateway struct {
	connections ConnectionSource
	client      *http.Client
}

func NewGateway(config GatewayConfig) *Gateway {
	client := config.HTTPClient
	if client == nil {
		client = newHTTPClient()
	}
	return &Gateway{connections: config.Connections, client: client}
}

// connection is one resolved connection. apiKey is unexported so a connection
// can be passed around without exposing the secret.
type connection struct {
	id      string
	name    string
	kind    Kind
	baseURL string
	model   string
	apiKey  string
}

func (c connection) label() string {
	if name := strings.TrimSpace(c.name); name != "" {
		return name
	}
	if c.id != "" {
		return c.id
	}
	return string(c.kind)
}

// keyOptional reports whether a loopback endpoint can work without a key. Local
// runtimes (Ollama, LM Studio, vLLM) accept anonymous requests; everything
// remote still needs a credential.
func keyOptional(baseURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || parsed.Host == "" {
		return false
	}
	host := parsed.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

func usable(c connection) bool {
	if strings.TrimSpace(c.model) == "" {
		return false
	}
	return strings.TrimSpace(c.apiKey) != "" || keyOptional(c.baseURL)
}

func incompleteReason(c connection) string {
	label := c.label()
	switch {
	case strings.TrimSpace(c.model) == "" && !keyOptional(c.baseURL):
		return fmt.Sprintf("%s is configured without a model", label)
	case strings.TrimSpace(c.apiKey) == "" && !keyOptional(c.baseURL):
		return fmt.Sprintf("%s is configured without an API key", label)
	case strings.TrimSpace(c.model) == "":
		return fmt.Sprintf("%s is configured without a model", label)
	}
	return fmt.Sprintf("%s is not ready", label)
}

func (g *Gateway) readConnections(ctx context.Context) ([]connection, string, error) {
	if g.connections == nil {
		return nil, "", nil
	}
	stored, activeID, err := g.connections.AIConnections(ctx)
	if err != nil {
		return nil, "", err
	}
	connections := make([]connection, 0, len(stored))
	for _, item := range stored {
		baseURL := strings.TrimSpace(item.BaseURL)
		if baseURL == "" {
			baseURL = defaultBaseURL(item.Kind)
		}
		apiKey, _ := g.connections.ResolveConnectionAPIKey(ctx, item.ID)
		connections = append(connections, connection{
			id:      item.ID,
			name:    item.Name,
			kind:    item.Kind,
			baseURL: baseURL,
			model:   strings.TrimSpace(item.Model),
			apiKey:  strings.TrimSpace(apiKey),
		})
	}
	return connections, activeID, nil
}

// resolve prefers the active connection when it is usable, then the first
// usable connection in list order. The reason is empty on success and is a
// short, secret-free explanation otherwise.
func (g *Gateway) resolve(ctx context.Context) (connection, string, error) {
	connections, activeID, err := g.readConnections(ctx)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			failure := transportError("", ctx, ctxErr)
			return connection{}, failure.Message, failure
		}
		reason := "the model settings could not be read"
		return connection{}, reason, &Error{Code: CodeNotConfigured, Message: reason, cause: err}
	}
	for _, candidate := range connections {
		if candidate.id == activeID && usable(candidate) {
			return candidate, "", nil
		}
	}
	for _, candidate := range connections {
		if usable(candidate) {
			return candidate, "", nil
		}
	}
	reason := "no model provider is configured"
	for _, candidate := range connections {
		if candidate.id == activeID {
			reason = incompleteReason(candidate)
			break
		}
	}
	if len(connections) > 0 && reason == "no model provider is configured" {
		reason = incompleteReason(connections[0])
	}
	return connection{}, reason, &Error{Code: CodeNotConfigured, Message: reason}
}

// Available reports whether a connection can serve requests. The reason is
// empty when true and a short explanation otherwise.
func (g *Gateway) Available(ctx context.Context) (bool, string) {
	_, reason, err := g.resolve(ctx)
	return err == nil, reason
}

// Resolve returns the adapter for the resolved connection. Callers that only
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

// Complete resolves the active connection and sends one request. Every
// failure, including no usable connection, is a typed *Error.
func (g *Gateway) Complete(ctx context.Context, request Request) (Response, error) {
	provider, err := g.Resolve(ctx)
	if err != nil {
		return Response{}, err
	}
	return provider.Complete(ctx, request)
}
