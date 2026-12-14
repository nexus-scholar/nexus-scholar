package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const anthropicFixture = `{
  "model": "claude-served",
  "content": [{"type": "text", "text": "hello "}, {"type": "tool_use", "text": "ignored"}, {"type": "text", "text": "world"}],
  "stop_reason": "end_turn",
  "usage": {"input_tokens": 12, "output_tokens": 4}
}`

func TestAnthropicComplete(t *testing.T) {
	var payload anthropicRequest
	var path, apiKey, version, contentType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		apiKey = r.Header.Get("x-api-key")
		version = r.Header.Get("anthropic-version")
		contentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_, _ = io.WriteString(w, anthropicFixture)
	}))
	defer server.Close()

	provider := NewAnthropic(AnthropicConfig{BaseURL: server.URL, Model: "claude-test", APIKey: "ak-secret"})
	temperature := 0.4
	response, err := provider.Complete(context.Background(), Request{
		System:      "be careful",
		Messages:    []Message{{Role: RoleUser, Content: "hi"}, {Role: RoleAssistant, Content: "hello"}, {Role: RoleUser, Content: "again"}},
		MaxTokens:   128,
		Temperature: &temperature,
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/v1/messages" {
		t.Fatalf("path = %q", path)
	}
	if apiKey != "ak-secret" || version != anthropicVersion || contentType != "application/json" {
		t.Fatalf("headers: key=%q version=%q content-type=%q", apiKey, version, contentType)
	}
	if payload.Model != "claude-test" || payload.MaxTokens != 128 || payload.System != "be careful" {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Temperature == nil || *payload.Temperature != 0.4 {
		t.Fatalf("temperature = %v", payload.Temperature)
	}
	if len(payload.Messages) != 3 {
		t.Fatalf("messages = %+v", payload.Messages)
	}
	for _, message := range payload.Messages {
		if message.Role == "system" {
			t.Fatalf("system prompt duplicated into messages: %+v", payload.Messages)
		}
	}
	if response.Text != "hello world" || response.Provider != string(KindAnthropic) || response.Model != "claude-served" ||
		response.Usage.InputTokens != 12 || response.Usage.OutputTokens != 4 || response.StopReason != StopEnd {
		t.Fatalf("response = %+v", response)
	}
}

func TestAnthropicJSONModeUsesSystemDirective(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(map[bool]string{true: "on", false: "off"}[enabled], func(t *testing.T) {
			var payload anthropicRequest
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&payload)
				_, _ = io.WriteString(w, anthropicFixture)
			}))
			defer server.Close()
			provider := NewAnthropic(AnthropicConfig{BaseURL: server.URL, Model: "m", APIKey: "k"})
			request := validRequest()
			request.JSONMode = enabled
			if _, err := provider.Complete(context.Background(), request); err != nil {
				t.Fatal(err)
			}
			if enabled {
				if !strings.Contains(payload.System, jsonOnlyDirective) || !strings.HasPrefix(payload.System, request.System) {
					t.Fatalf("system = %q, want original prompt plus JSON directive", payload.System)
				}
			} else if payload.System != request.System {
				t.Fatalf("system = %q, want unchanged", payload.System)
			}
		})
	}
}

func TestAnthropicJSONModeWithoutSystemPrompt(t *testing.T) {
	var payload anthropicRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&payload)
		_, _ = io.WriteString(w, anthropicFixture)
	}))
	defer server.Close()
	provider := NewAnthropic(AnthropicConfig{BaseURL: server.URL, Model: "m", APIKey: "k"})
	request := validRequest()
	request.System = ""
	request.JSONMode = true
	if _, err := provider.Complete(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if payload.System != jsonOnlyDirective {
		t.Fatalf("system = %q, want directive", payload.System)
	}
}

func TestAnthropicMaxTokensAlwaysSent(t *testing.T) {
	var payload anthropicRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&payload)
		_, _ = io.WriteString(w, anthropicFixture)
	}))
	defer server.Close()
	provider := NewAnthropic(AnthropicConfig{BaseURL: server.URL, Model: "m", APIKey: "k"})
	if _, err := provider.Complete(context.Background(), validRequest()); err != nil {
		t.Fatal(err)
	}
	if payload.MaxTokens != DefaultMaxTokens {
		t.Fatalf("max_tokens = %d, want default %d", payload.MaxTokens, DefaultMaxTokens)
	}
}

func TestAnthropicErrorMapping(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		code   ErrorCode
	}{
		{"unauthorized", http.StatusUnauthorized, `{"error":{"type":"authentication_error"}}`, CodeAuth},
		{"forbidden", http.StatusForbidden, ``, CodeAuth},
		{"rate limited", http.StatusTooManyRequests, `{"error":{"type":"rate_limit_error"}}`, CodeRateLimited},
		{"server", http.StatusInternalServerError, `{"error":{"type":"api_error"}}`, CodeServer},
		{"bad request", http.StatusBadRequest, `{"error":{"type":"invalid_request_error"}}`, CodeInvalidRequest},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(testCase.status)
				_, _ = io.WriteString(w, testCase.body)
			}))
			defer server.Close()
			provider := NewAnthropic(AnthropicConfig{BaseURL: server.URL, Model: "m", APIKey: "ak-secret-canary"})
			_, err := provider.Complete(context.Background(), validRequest())
			failure := AsError(err)
			if failure == nil || failure.Code != testCase.code || failure.Status != testCase.status {
				t.Fatalf("error = %+v", failure)
			}
			if strings.Contains(failure.Error(), "ak-secret-canary") {
				t.Fatalf("error leaked the key: %q", failure.Error())
			}
		})
	}
}

func TestAnthropicMalformedResponses(t *testing.T) {
	cases := map[string]string{
		"not json":   `not json`,
		"no content": `{"content":[]}`,
		"no text":    `{"content":[{"type":"tool_use","text":""}]}`,
		"empty body": ``,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, body)
			}))
			defer server.Close()
			provider := NewAnthropic(AnthropicConfig{BaseURL: server.URL, Model: "m", APIKey: "k"})
			_, err := provider.Complete(context.Background(), validRequest())
			if CodeOf(err) != CodeInvalidResponse {
				t.Fatalf("error = %v, want invalid_response", err)
			}
		})
	}
}

func TestAnthropicStopReasons(t *testing.T) {
	cases := map[string]StopReason{
		"end_turn":      StopEnd,
		"stop_sequence": StopEnd,
		"max_tokens":    StopLength,
		"refusal":       StopContentFilter,
		"tool_use":      StopOther,
		"pause_turn":    StopOther,
		"":              StopOther,
	}
	for reason, want := range cases {
		if got := anthropicStopReason(reason); got != want {
			t.Fatalf("anthropicStopReason(%q) = %q, want %q", reason, got, want)
		}
	}
}
