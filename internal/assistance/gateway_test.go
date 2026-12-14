package assistance

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/internal/ai"
	"app/internal/inception"
)

const gatewayCanaryKey = "CANARY-GATEWAY-KEY-001"

type testConnections struct {
	items  []ai.Connection
	active string
	keys   map[string]string
}

func (c testConnections) AIConnections(context.Context) ([]ai.Connection, string, error) {
	return c.items, c.active, nil
}

func (c testConnections) ResolveConnectionAPIKey(_ context.Context, connectionID string) (string, string) {
	if key := c.keys[connectionID]; key != "" {
		return key, "stored"
	}
	return "", "none"
}

func gatewayConnections(baseURL, model string) testConnections {
	return testConnections{
		items:  []ai.Connection{{ID: "conn-1", Name: "Local model", Kind: ai.KindOpenAICompatible, BaseURL: baseURL, Model: model}},
		active: "conn-1",
		keys:   map[string]string{"conn-1": gatewayCanaryKey},
	}
}

func TestGatewayProviderSendsBoundedJSONModeRequest(t *testing.T) {
	const content = `{"contract_version":1,"proposals":[]}`
	var payload struct {
		Model          string   `json:"model"`
		MaxTokens      int      `json:"max_tokens"`
		Temperature    *float64 `json:"temperature"`
		ResponseFormat *struct {
			Type string `json:"type"`
		} `json:"response_format"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	var rawBody string
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		rawBody = string(raw)
		authorization = r.Header.Get("Authorization")
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   "served-model",
			"choices": []map[string]any{{"message": map[string]any{"content": content}, "finish_reason": "stop"}},
		})
	}))
	defer server.Close()

	provider := NewGatewayProvider(ai.NewGateway(ai.GatewayConfig{Connections: gatewayConnections(server.URL, "test-model")}))
	if provider.Name() != string(ai.KindOpenAICompatible) || provider.Model() != "test-model" {
		t.Fatalf("identity = %q/%q", provider.Name(), provider.Model())
	}
	if provider.PromptVersion() != PromptVersion {
		t.Fatalf("prompt version = %q, want %q", provider.PromptVersion(), PromptVersion)
	}
	output, err := provider.GenerateWithDraft(context.Background(), fixturePromptRequest(), fixturePromptDraft())
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != content {
		t.Fatalf("output = %q, want the provider text verbatim", output)
	}
	if authorization != "Bearer "+gatewayCanaryKey {
		t.Fatalf("authorization = %q", authorization)
	}
	if payload.Model != "test-model" || payload.MaxTokens != MaxCompletionTokens {
		t.Fatalf("request model/max_tokens = %q/%d", payload.Model, payload.MaxTokens)
	}
	if MaxCompletionTokens <= 0 || MaxCompletionTokens > ai.MaxTokensLimit {
		t.Fatalf("MaxCompletionTokens = %d is not bounded by the gateway limit %d", MaxCompletionTokens, ai.MaxTokensLimit)
	}
	if payload.ResponseFormat == nil || payload.ResponseFormat.Type != "json_object" {
		t.Fatalf("response_format = %+v, want json_object", payload.ResponseFormat)
	}
	if payload.Temperature != nil {
		t.Fatalf("temperature = %v, want the provider default", *payload.Temperature)
	}
	if len(payload.Messages) != 1 || payload.Messages[0].Role != string(ai.RoleUser) {
		t.Fatalf("messages = %+v", payload.Messages)
	}
	if !strings.Contains(payload.Messages[0].Content, "## Output schema (contract_version 1)") ||
		!strings.Contains(payload.Messages[0].Content, "## Research brief") {
		t.Fatalf("message is not the rendered prompt: %s", payload.Messages[0].Content)
	}
	if strings.Contains(rawBody, gatewayCanaryKey) {
		t.Fatal("outgoing request body contains the API key")
	}
}

func TestGatewayProviderNotConfigured(t *testing.T) {
	provider := NewGatewayProvider(ai.NewGateway(ai.GatewayConfig{Connections: testConnections{}}))
	if provider.Name() != "ai-gateway" || provider.Model() != "unconfigured" {
		t.Fatalf("identity without a connection = %q/%q", provider.Name(), provider.Model())
	}
	_, err := provider.GenerateWithDraft(context.Background(), fixturePromptRequest(), fixturePromptDraft())
	if ai.CodeOf(err) != ai.CodeNotConfigured {
		t.Fatalf("error = %v, want not_configured", err)
	}
}

func TestGatewayProviderAuthError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"bad key `+gatewayCanaryKey+`"}}`)
	}))
	defer server.Close()
	provider := NewGatewayProvider(ai.NewGateway(ai.GatewayConfig{Connections: gatewayConnections(server.URL, "test-model")}))
	_, err := provider.GenerateWithDraft(context.Background(), fixturePromptRequest(), fixturePromptDraft())
	if ai.CodeOf(err) != ai.CodeAuth {
		t.Fatalf("error = %v, want auth", err)
	}
	if strings.Contains(err.Error(), gatewayCanaryKey) {
		t.Fatalf("error leaked the key: %q", err.Error())
	}
}

func TestGatewayProviderGenerateRequiresDraftContext(t *testing.T) {
	provider := NewGatewayProvider(ai.NewGateway(ai.GatewayConfig{Connections: testConnections{}}))
	_, err := provider.Generate(context.Background(), inception.AssistanceRequest{})
	if !errors.Is(err, ErrDraftContextRequired) {
		t.Fatalf("error = %v, want ErrDraftContextRequired", err)
	}
}
