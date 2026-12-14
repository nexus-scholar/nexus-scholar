package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProbeNotConfiguredMakesNoRequest(t *testing.T) {
	called := false
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, http.ErrHandlerTimeout
	})}
	gateway := NewGateway(GatewayConfig{Connections: fakeConnections{}, HTTPClient: client})
	result := gateway.Probe(context.Background())
	if called {
		t.Fatal("probe made a network call with no configured provider")
	}
	if result.Available || result.Provider != "" || result.Model != "" || result.Latency != 0 {
		t.Fatalf("result = %+v", result)
	}
	if result.Error == nil || result.Error.Code != CodeNotConfigured {
		t.Fatalf("error = %+v, want not_configured", result.Error)
	}
}

func TestProbeConfigured(t *testing.T) {
	var payload openAIRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_, _ = io.WriteString(w, openAIFixture)
	}))
	defer server.Close()
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("one",
		fakeConnection{id: "one", name: "One", kind: KindOpenAICompatible, baseURL: server.URL, model: "probe-model", key: "k"},
	)})
	result := gateway.Probe(context.Background())
	if !result.Available || result.Provider != string(KindOpenAICompatible) || result.Model != "probe-model" || result.Error != nil {
		t.Fatalf("result = %+v", result)
	}
	if payload.MaxTokens != 1 {
		t.Fatalf("probe max_tokens = %d, want 1", payload.MaxTokens)
	}
}

func TestProbeAnthropicSendsMinimalRequest(t *testing.T) {
	var payload anthropicRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "ak" || r.Header.Get("anthropic-version") != anthropicVersion {
			t.Errorf("unexpected probe request: path=%q key=%q version=%q", r.URL.Path, r.Header.Get("x-api-key"), r.Header.Get("anthropic-version"))
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		_, _ = io.WriteString(w, anthropicFixture)
	}))
	defer server.Close()
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("claude",
		fakeConnection{id: "claude", name: "Claude", kind: KindAnthropic, baseURL: server.URL, model: "claude", key: "ak"},
	)})
	result := gateway.Probe(context.Background())
	if !result.Available || result.Provider != string(KindAnthropic) || result.Model != "claude" || result.Error != nil {
		t.Fatalf("result = %+v", result)
	}
	if payload.MaxTokens != 1 || len(payload.Messages) != 1 || payload.Messages[0].Role != "user" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestProbeSpecificConnection(t *testing.T) {
	var seenAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, openAIFixture)
	}))
	defer server.Close()
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("first",
		fakeConnection{id: "first", name: "First", kind: KindOpenAICompatible, baseURL: server.URL, model: "first-model", key: "first-key"},
		fakeConnection{id: "second", name: "Second", kind: KindOpenAICompatible, baseURL: server.URL, model: "second-model", key: "second-key"},
	)})
	result := gateway.ProbeConnection(context.Background(), "second")
	if !result.Available || result.Model != "second-model" || result.Error != nil {
		t.Fatalf("result = %+v", result)
	}
	if seenAuth != "Bearer second-key" {
		t.Fatalf("authorization = %q, want the second connection's key", seenAuth)
	}
}

func TestProbeUnknownOrIncompleteConnectionMakesNoRequest(t *testing.T) {
	called := false
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, http.ErrHandlerTimeout
	})}
	gateway := NewGateway(GatewayConfig{
		Connections: newFakeConnections("half", fakeConnection{id: "half", name: "Half", kind: KindOpenAICompatible, model: "m"}),
		HTTPClient:  client,
	})
	result := gateway.ProbeConnection(context.Background(), "missing")
	if called || result.Error == nil || result.Error.Code != CodeNotConfigured {
		t.Fatalf("missing result = %+v", result)
	}
	result = gateway.ProbeConnection(context.Background(), "half")
	if called || result.Error == nil || result.Error.Code != CodeNotConfigured || !strings.Contains(result.Error.Message, "without an API key") {
		t.Fatalf("incomplete result = %+v", result)
	}
}

func TestProbeFailureIsRedacted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"error":{"message":"sk-secret-canary exploded"}}`)
	}))
	defer server.Close()
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("one",
		fakeConnection{id: "one", name: "One", kind: KindOpenAICompatible, baseURL: server.URL, model: "m", key: "sk-secret-canary"},
	)})
	result := gateway.Probe(context.Background())
	if result.Available || result.Error == nil || result.Error.Code != CodeServer {
		t.Fatalf("result = %+v", result)
	}
	if strings.Contains(result.Error.Error(), "sk-secret-canary") || strings.Contains(result.Error.Error(), "exploded") {
		t.Fatalf("error leaked provider text: %q", result.Error.Error())
	}
}

func TestProbeTimeout(t *testing.T) {
	server, release := blockingServer()
	defer server.Close()
	defer close(release)
	gateway := NewGateway(GatewayConfig{Connections: newFakeConnections("one",
		fakeConnection{id: "one", name: "One", kind: KindOpenAICompatible, baseURL: server.URL, model: "m", key: "k"},
	)})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	result := gateway.Probe(ctx)
	if result.Available || result.Error == nil || result.Error.Code != CodeTimeout {
		t.Fatalf("result = %+v, want timeout", result)
	}
	if result.Latency <= 0 {
		t.Fatalf("latency = %v, want the failed attempt measured", result.Latency)
	}
}
