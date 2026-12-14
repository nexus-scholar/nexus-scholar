package ai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeConnection struct {
	id      string
	name    string
	kind    Kind
	baseURL string
	model   string
	key     string
}

type fakeConnections struct {
	items  []Connection
	active string
	keys   map[string]string
	err    error
}

func (f fakeConnections) AIConnections(ctx context.Context) ([]Connection, string, error) {
	if f.err != nil {
		return nil, "", f.err
	}
	return f.items, f.active, nil
}

func (f fakeConnections) ResolveConnectionAPIKey(ctx context.Context, connectionID string) (string, string) {
	if f.err != nil {
		return "", "none"
	}
	if key := f.keys[connectionID]; key != "" {
		return key, "stored"
	}
	return "", "none"
}

func newFakeConnections(active string, items ...fakeConnection) fakeConnections {
	keys := map[string]string{}
	connections := make([]Connection, 0, len(items))
	for _, item := range items {
		connections = append(connections, Connection{
			ID:      item.id,
			Name:    item.name,
			Kind:    item.kind,
			BaseURL: item.baseURL,
			Model:   item.model,
		})
		if item.key != "" {
			keys[item.id] = item.key
		}
	}
	return fakeConnections{items: connections, active: active, keys: keys}
}

func TestGatewayPrefersActiveConnection(t *testing.T) {
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("claude",
		fakeConnection{id: "gpt", name: "Work GPT", kind: KindOpenAICompatible, model: "gpt-model", key: "k1"},
		fakeConnection{id: "claude", name: "Work Claude", kind: KindAnthropic, model: "claude-model", key: "k2"},
	)})
	provider, err := gateway.Resolve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if provider.Name() != string(KindAnthropic) || provider.Model() != "claude-model" {
		t.Fatalf("provider = %q/%q", provider.Name(), provider.Model())
	}
}

func TestGatewayFallsBackToFirstCompleteConnection(t *testing.T) {
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("missing",
		fakeConnection{id: "incomplete", name: "Half", kind: KindOpenAICompatible, model: "gpt-model"},
		fakeConnection{id: "local", name: "Local", kind: KindGemini, model: "gemini-model", key: "k"},
		fakeConnection{id: "other", name: "Other", kind: KindAnthropic, model: "claude", key: "k"},
	)})
	provider, err := gateway.Resolve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if provider.Name() != string(KindGemini) || provider.Model() != "gemini-model" {
		t.Fatalf("provider = %q/%q", provider.Name(), provider.Model())
	}
}

func TestGatewayLocalConnectionWithoutKey(t *testing.T) {
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("local",
		fakeConnection{id: "local", name: "Ollama", kind: KindOpenAICompatible, baseURL: "http://127.0.0.1:11434/v1", model: "llama3.2"},
	)})
	available, reason := gateway.Available(context.Background())
	if !available || reason != "" {
		t.Fatalf("Available() = %v, %q", available, reason)
	}
}

func TestGatewayNotConfigured(t *testing.T) {
	ctx := context.Background()
	gateway := NewGateway(GatewayConfig{Connections: fakeConnections{}})
	available, reason := gateway.Available(ctx)
	if available || reason != "no model provider is configured" {
		t.Fatalf("Available() = %v, %q", available, reason)
	}
	if _, err := gateway.Resolve(ctx); CodeOf(err) != CodeNotConfigured {
		t.Fatalf("Resolve() error = %v, want not_configured", err)
	}
	if _, err := gateway.Complete(ctx, validRequest()); CodeOf(err) != CodeNotConfigured {
		t.Fatalf("Complete() error = %v, want not_configured", err)
	}
}

func TestGatewayIncompleteConnectionReason(t *testing.T) {
	cases := []struct {
		name string
		item fakeConnection
		want string
	}{
		{"missing key", fakeConnection{id: "a", name: "Work GPT", kind: KindOpenAICompatible, model: "gpt"}, "Work GPT is configured without an API key"},
		{"missing model", fakeConnection{id: "a", name: "Work Claude", kind: KindAnthropic, key: "k"}, "Work Claude is configured without a model"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			gateway := NewGateway(GatewayConfig{Connections: newFakeConnections(testCase.item.id, testCase.item)})
			available, reason := gateway.Available(context.Background())
			if available || reason != testCase.want {
				t.Fatalf("Available() = %v, %q, want false %q", available, reason, testCase.want)
			}
		})
	}
}

func TestGatewayConnectionReadFailure(t *testing.T) {
	boom := errors.New("catalog is closed")
	gateway := NewGateway(GatewayConfig{Connections: fakeConnections{err: boom}})
	available, reason := gateway.Available(context.Background())
	if available || reason != "the model settings could not be read" {
		t.Fatalf("Available() = %v, %q", available, reason)
	}
	_, err := gateway.Resolve(context.Background())
	if CodeOf(err) != CodeNotConfigured || !errors.Is(err, boom) {
		t.Fatalf("Resolve() error = %v, want not_configured wrapping the cause", err)
	}
}

func TestGatewayDefaultBaseURLs(t *testing.T) {
	cases := []struct {
		kind Kind
		want string
	}{
		{KindOpenAICompatible, defaultOpenAIBaseURL},
		{KindAnthropic, defaultAnthropicBaseURL},
		{KindGemini, defaultGeminiBaseURL},
	}
	for _, testCase := range cases {
		t.Run(string(testCase.kind), func(t *testing.T) {
			gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("c",
				fakeConnection{id: "c", name: "C", kind: testCase.kind, model: "m", key: "k"},
			)})
			resolved, _, err := gateway.resolve(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if resolved.baseURL != testCase.want {
				t.Fatalf("base URL = %q, want %q", resolved.baseURL, testCase.want)
			}
		})
	}
}

func TestGatewayRoutesToAnthropic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "ak" {
			t.Errorf("x-api-key = %q", r.Header.Get("x-api-key"))
		}
		_, _ = io.WriteString(w, anthropicFixture)
	}))
	defer server.Close()
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("claude",
		fakeConnection{id: "claude", name: "Claude", kind: KindAnthropic, baseURL: server.URL, model: "claude", key: "ak"},
	)})
	response, err := gateway.Complete(context.Background(), validRequest())
	if err != nil {
		t.Fatal(err)
	}
	if response.Provider != string(KindAnthropic) || response.Text != "hello world" {
		t.Fatalf("response = %+v", response)
	}
}

func TestGatewayRoutesGeminiThroughOpenAICompatible(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/openai/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer gemini-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		_, _ = io.WriteString(w, openAIFixture)
	}))
	defer server.Close()
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("gemini",
		fakeConnection{id: "gemini", name: "Gemini", kind: KindGemini, baseURL: server.URL + "/v1beta/openai", model: "gemini-model", key: "gemini-key"},
	)})
	response, err := gateway.Complete(context.Background(), validRequest())
	if err != nil {
		t.Fatal(err)
	}
	if response.Provider != string(KindGemini) || response.Text != `{"answer":42}` {
		t.Fatalf("response = %+v", response)
	}
}

// TestGatewayAcceptsSourceResolvedKey checks that a key the source resolved
// from the environment is treated exactly like a stored one. The
// stored/environment precedence itself lives in workspace.ResolveConnectionAPIKey
// and is covered by its own test.
func TestGatewayAcceptsSourceResolvedKey(t *testing.T) {
	gateway := NewGateway(GatewayConfig{Connections: fakeConnections{
		items:  []Connection{{ID: "one", Name: "One", Kind: KindOpenAICompatible, Model: "gpt-env"}},
		active: "one",
		keys:   map[string]string{"one": "env-secret"},
	}})
	available, reason := gateway.Available(context.Background())
	if !available || reason != "" {
		t.Fatalf("Available() = %v, %q", available, reason)
	}
	provider, err := gateway.Resolve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if provider.Name() != string(KindOpenAICompatible) || provider.Model() != "gpt-env" {
		t.Fatalf("provider = %q/%q", provider.Name(), provider.Model())
	}
}
