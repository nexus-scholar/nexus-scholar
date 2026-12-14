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
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{}, HTTPClient: client})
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
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: map[string]profileEntry{
		"openai_compatible": {baseURL: server.URL, model: "probe-model", key: "k"},
	}}})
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
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: map[string]profileEntry{
		"anthropic": {baseURL: server.URL, model: "claude", key: "ak"},
	}}})
	result := gateway.Probe(context.Background())
	if !result.Available || result.Provider != string(KindAnthropic) || result.Model != "claude" || result.Error != nil {
		t.Fatalf("result = %+v", result)
	}
	if payload.MaxTokens != 1 || len(payload.Messages) != 1 || payload.Messages[0].Role != "user" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestProbeFailureIsRedacted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"error":{"message":"sk-secret-canary exploded"}}`)
	}))
	defer server.Close()
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: map[string]profileEntry{
		"openai_compatible": {baseURL: server.URL, model: "m", key: "sk-secret-canary"},
	}}})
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
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: map[string]profileEntry{
		"openai_compatible": {baseURL: server.URL, model: "m", key: "k"},
	}}})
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
