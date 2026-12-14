package ai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

type profileEntry struct {
	baseURL string
	model   string
	key     string
}

type fakeProfiles struct {
	profiles   map[string]profileEntry
	resolveKey func(provider string) (string, string)
	err        error
}

func (f fakeProfiles) LLMBaseURL(ctx context.Context, provider string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.profiles[provider].baseURL, nil
}

func (f fakeProfiles) LLMModel(ctx context.Context, provider string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.profiles[provider].model, nil
}

func (f fakeProfiles) ResolveAPIKey(ctx context.Context, provider string) (string, string) {
	if f.resolveKey != nil {
		return f.resolveKey(provider)
	}
	if key := f.profiles[provider].key; key != "" {
		return key, "stored"
	}
	return "", "none"
}

func TestGatewayResolutionPriority(t *testing.T) {
	ctx := context.Background()
	all := map[string]profileEntry{
		"openai_compatible": {model: "gpt-model", key: "k1"},
		"anthropic":         {model: "claude-model", key: "k2"},
		"gemini":            {model: "gemini-model", key: "k3"},
	}
	cases := []struct {
		name     string
		profiles map[string]profileEntry
		want     string
		model    string
	}{
		{"all configured prefers openai_compatible", all, "openai_compatible", "gpt-model"},
		{"anthropic next", map[string]profileEntry{"anthropic": all["anthropic"], "gemini": all["gemini"]}, "anthropic", "claude-model"},
		{"gemini last", map[string]profileEntry{"gemini": all["gemini"]}, "gemini", "gemini-model"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: testCase.profiles}})
			provider, err := gateway.Resolve(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if provider.Name() != testCase.want || provider.Model() != testCase.model {
				t.Fatalf("provider = %q/%q, want %q/%q", provider.Name(), provider.Model(), testCase.want, testCase.model)
			}
		})
	}
}

func TestGatewaySkipsIncompleteProfiles(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name     string
		profiles map[string]profileEntry
		want     string
	}{
		{"model without key", map[string]profileEntry{
			"openai_compatible": {model: "gpt-model"},
			"anthropic":         {model: "claude-model", key: "k"},
		}, "anthropic"},
		{"key without model", map[string]profileEntry{
			"openai_compatible": {key: "k"},
			"anthropic":         {model: "claude-model", key: "k"},
		}, "anthropic"},
		{"base url alone is not configured", map[string]profileEntry{
			"openai_compatible": {baseURL: "https://example.test"},
			"gemini":            {model: "gemini-model", key: "k"},
		}, "gemini"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: testCase.profiles}})
			provider, err := gateway.Resolve(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if provider.Name() != testCase.want {
				t.Fatalf("provider = %q, want %q", provider.Name(), testCase.want)
			}
		})
	}
}

func TestGatewayNotConfigured(t *testing.T) {
	ctx := context.Background()
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{}})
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

func TestGatewayIncompleteProfileReason(t *testing.T) {
	cases := []struct {
		name     string
		profiles map[string]profileEntry
		want     string
	}{
		{"missing key", map[string]profileEntry{"openai_compatible": {model: "gpt"}}, "openai_compatible is configured without an API key"},
		{"missing model", map[string]profileEntry{"anthropic": {key: "k"}}, "anthropic is configured without a model"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: testCase.profiles}})
			available, reason := gateway.Available(context.Background())
			if available || reason != testCase.want {
				t.Fatalf("Available() = %v, %q, want false %q", available, reason, testCase.want)
			}
		})
	}
}

func TestGatewayProfileReadFailure(t *testing.T) {
	boom := errors.New("catalog is closed")
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{err: boom}})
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
			gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: map[string]profileEntry{
				string(testCase.kind): {model: "m", key: "k"},
			}}})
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
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: map[string]profileEntry{
		"anthropic": {baseURL: server.URL, model: "claude", key: "ak"},
	}}})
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
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{profiles: map[string]profileEntry{
		"gemini": {baseURL: server.URL + "/v1beta/openai", model: "gemini-model", key: "gemini-key"},
	}}})
	response, err := gateway.Complete(context.Background(), validRequest())
	if err != nil {
		t.Fatal(err)
	}
	if response.Provider != string(KindGemini) || response.Text != `{"answer":42}` {
		t.Fatalf("response = %+v", response)
	}
}

// TestGatewayAcceptsEnvironmentResolvedKey checks that a key the source
// resolved from the environment is treated exactly like a stored one. The
// stored/environment precedence itself lives in workspace.ResolveAPIKey and is
// covered by its own test.
func TestGatewayAcceptsEnvironmentResolvedKey(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "env-secret")
	gateway := NewGateway(GatewayConfig{Profiles: fakeProfiles{
		profiles: map[string]profileEntry{"openai_compatible": {model: "gpt-env"}},
		resolveKey: func(provider string) (string, string) {
			if provider == "openai_compatible" {
				if key := os.Getenv("OPENAI_API_KEY"); key != "" {
					return key, "environment"
				}
			}
			return "", "none"
		},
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
