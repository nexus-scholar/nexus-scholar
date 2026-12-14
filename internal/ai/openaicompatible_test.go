package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const openAIFixture = `{
  "model": "served-model",
  "choices": [{"message": {"content": "{\"answer\":42}"}, "finish_reason": "stop"}],
  "usage": {"prompt_tokens": 11, "completion_tokens": 7}
}`

func TestOpenAICompatibleComplete(t *testing.T) {
	var payload openAIRequest
	var path, authorization, contentType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		authorization = r.Header.Get("Authorization")
		contentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_, _ = io.WriteString(w, openAIFixture)
	}))
	defer server.Close()

	provider := NewOpenAICompatible(OpenAICompatibleConfig{BaseURL: server.URL, Model: "request-model", APIKey: "sk-test-secret"})
	temperature := 0.25
	response, err := provider.Complete(context.Background(), Request{
		System:      "be brief",
		Messages:    []Message{{Role: RoleUser, Content: "hi"}},
		MaxTokens:   64,
		Temperature: &temperature,
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/v1/chat/completions" {
		t.Fatalf("path = %q", path)
	}
	if authorization != "Bearer sk-test-secret" {
		t.Fatalf("authorization = %q", authorization)
	}
	if contentType != "application/json" {
		t.Fatalf("content type = %q", contentType)
	}
	if payload.Model != "request-model" || payload.MaxTokens != 64 {
		t.Fatalf("payload = %+v", payload)
	}
	if len(payload.Messages) != 2 || payload.Messages[0].Role != "system" || payload.Messages[0].Content != "be brief" ||
		payload.Messages[1].Role != "user" || payload.Messages[1].Content != "hi" {
		t.Fatalf("messages = %+v", payload.Messages)
	}
	if payload.Temperature == nil || *payload.Temperature != 0.25 {
		t.Fatalf("temperature = %v", payload.Temperature)
	}
	if payload.ResponseFormat != nil {
		t.Fatalf("response_format sent without JSON mode: %+v", payload.ResponseFormat)
	}
	if response.Text != `{"answer":42}` || response.Provider != string(KindOpenAICompatible) || response.Model != "served-model" ||
		response.Usage.InputTokens != 11 || response.Usage.OutputTokens != 7 || response.StopReason != StopEnd {
		t.Fatalf("response = %+v", response)
	}
}

func TestOpenAICompatibleJSONMode(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(map[bool]string{true: "on", false: "off"}[enabled], func(t *testing.T) {
			var payload openAIRequest
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Errorf("decode request: %v", err)
				}
				_, _ = io.WriteString(w, openAIFixture)
			}))
			defer server.Close()
			provider := NewOpenAICompatible(OpenAICompatibleConfig{BaseURL: server.URL, Model: "m", APIKey: "k"})
			request := validRequest()
			request.JSONMode = enabled
			if _, err := provider.Complete(context.Background(), request); err != nil {
				t.Fatal(err)
			}
			if enabled {
				if payload.ResponseFormat == nil || payload.ResponseFormat.Type != "json_object" {
					t.Fatalf("response_format = %+v", payload.ResponseFormat)
				}
			} else if payload.ResponseFormat != nil {
				t.Fatalf("response_format = %+v, want absent", payload.ResponseFormat)
			}
		})
	}
}

func TestOpenAICompatibleDefaultsAndModelFallback(t *testing.T) {
	var payload openAIRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&payload)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"plain"},"finish_reason":"length"}],"usage":{"prompt_tokens":-1,"completion_tokens":2}}`)
	}))
	defer server.Close()
	provider := NewOpenAICompatible(OpenAICompatibleConfig{BaseURL: server.URL, Model: "configured-model", APIKey: "k"})
	response, err := provider.Complete(context.Background(), validRequest())
	if err != nil {
		t.Fatal(err)
	}
	if payload.MaxTokens != DefaultMaxTokens {
		t.Fatalf("max_tokens = %d, want default", payload.MaxTokens)
	}
	if response.Model != "configured-model" {
		t.Fatalf("model = %q, want configured fallback", response.Model)
	}
	if response.Usage.InputTokens != 0 || response.Usage.OutputTokens != 2 {
		t.Fatalf("usage = %+v", response.Usage)
	}
	if response.StopReason != StopLength {
		t.Fatalf("stop = %q", response.StopReason)
	}
}

func TestOpenAICompatibleErrorMapping(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		body      string
		code      ErrorCode
		retryable bool
	}{
		{"unauthorized", http.StatusUnauthorized, `{"error":{"message":"bad key sk-secret-canary"}}`, CodeAuth, false},
		{"forbidden", http.StatusForbidden, `{"error":{"message":"forbidden"}}`, CodeAuth, false},
		{"rate limited", http.StatusTooManyRequests, `{"error":{"code":"rate_limit_exceeded"}}`, CodeRateLimited, true},
		{"quota", http.StatusTooManyRequests, `{"error":{"code":"insufficient_quota"}}`, CodeQuota, false},
		{"payment required", http.StatusPaymentRequired, ``, CodeQuota, false},
		{"server", http.StatusInternalServerError, `{"error":{"message":"boom"}}`, CodeServer, true},
		{"unavailable", http.StatusServiceUnavailable, ``, CodeServer, true},
		{"bad request", http.StatusBadRequest, `{"error":{"message":"bad"}}`, CodeInvalidRequest, false},
		{"not found", http.StatusNotFound, ``, CodeInvalidRequest, false},
		{"request timeout", http.StatusRequestTimeout, ``, CodeTimeout, true},
		{"gateway timeout", http.StatusGatewayTimeout, ``, CodeTimeout, true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(testCase.status)
				_, _ = io.WriteString(w, testCase.body)
			}))
			defer server.Close()
			provider := NewOpenAICompatible(OpenAICompatibleConfig{BaseURL: server.URL, Model: "m", APIKey: "sk-secret-canary"})
			_, err := provider.Complete(context.Background(), validRequest())
			failure := AsError(err)
			if failure == nil {
				t.Fatalf("error = %v, want typed gateway error", err)
			}
			if failure.Code != testCase.code || failure.Status != testCase.status || failure.Retryable != testCase.retryable {
				t.Fatalf("error = %+v", failure)
			}
			if strings.Contains(failure.Error(), "sk-secret-canary") || strings.Contains(failure.Error(), "boom") {
				t.Fatalf("error leaked provider text: %q", failure.Error())
			}
		})
	}
}

func TestOpenAICompatibleMalformedResponses(t *testing.T) {
	cases := map[string]string{
		"not json":     `not json`,
		"no choices":   `{}`,
		"empty choice": `{"choices":[]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, body)
			}))
			defer server.Close()
			provider := NewOpenAICompatible(OpenAICompatibleConfig{BaseURL: server.URL, Model: "m", APIKey: "k"})
			_, err := provider.Complete(context.Background(), validRequest())
			if CodeOf(err) != CodeInvalidResponse {
				t.Fatalf("error = %v, want invalid_response", err)
			}
		})
	}

	t.Run("oversized", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, strings.Repeat("x", maxResponseBytes+1))
		}))
		defer server.Close()
		provider := NewOpenAICompatible(OpenAICompatibleConfig{BaseURL: server.URL, Model: "m", APIKey: "k"})
		_, err := provider.Complete(context.Background(), validRequest())
		if CodeOf(err) != CodeInvalidResponse {
			t.Fatalf("error = %v, want invalid_response", err)
		}
	})
}

func TestOpenAICompatibleTimeout(t *testing.T) {
	server, release := blockingServer()
	defer server.Close()
	defer close(release)
	provider := NewOpenAICompatible(OpenAICompatibleConfig{BaseURL: server.URL, Model: "m", APIKey: "k"})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := provider.Complete(ctx, validRequest())
	failure := AsError(err)
	if failure == nil || failure.Code != CodeTimeout || !failure.Retryable {
		t.Fatalf("error = %+v, want timeout", failure)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error %v does not wrap the deadline", err)
	}
}

func TestOpenAICompatibleNetworkError(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("dial failed for https://user:secret@example.test")
	})}
	provider := NewOpenAICompatible(OpenAICompatibleConfig{BaseURL: "https://example.test", Model: "m", APIKey: "sk-secret", HTTPClient: client})
	_, err := provider.Complete(context.Background(), validRequest())
	failure := AsError(err)
	if failure == nil || failure.Code != CodeNetwork || !failure.Retryable {
		t.Fatalf("error = %+v, want network", failure)
	}
	if strings.Contains(failure.Error(), "secret") || strings.Contains(failure.Error(), "example.test") {
		t.Fatalf("error leaked transport detail: %q", failure.Error())
	}
}

func TestOpenAICompatibleCancellation(t *testing.T) {
	server, release := blockingServer()
	defer server.Close()
	defer close(release)
	provider := NewOpenAICompatible(OpenAICompatibleConfig{BaseURL: server.URL, Model: "m", APIKey: "k"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	_, err := provider.Complete(ctx, validRequest())
	failure := AsError(err)
	if failure == nil || failure.Code != CodeNetwork || failure.Retryable {
		t.Fatalf("error = %+v, want non-retryable cancellation", failure)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v does not wrap cancellation", err)
	}
}

func TestOpenAIStopReasons(t *testing.T) {
	cases := map[string]StopReason{
		"stop":           StopEnd,
		"length":         StopLength,
		"content_filter": StopContentFilter,
		"tool_calls":     StopOther,
		"":               StopOther,
	}
	for reason, want := range cases {
		if got := openAIStopReason(reason); got != want {
			t.Fatalf("openAIStopReason(%q) = %q, want %q", reason, got, want)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// blockingServer accepts one request and holds it until the test closes the
// returned channel. Callers must close the channel before server.Close, so
// defer close(release) after defer server.Close().
func blockingServer() (*httptest.Server, chan struct{}) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
	}))
	return server, release
}
