package ai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListModelsOpenAICompatible(t *testing.T) {
	var seenAuth, seenPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		seenPath = r.URL.Path
		_, _ = io.WriteString(w, `{"data":[{"id":"zeta"},{"id":"alpha"},{"id":"alpha"}]}`)
	}))
	defer server.Close()
	models, err := ListModels(context.Background(), nil, ModelSource{Kind: KindOpenAICompatible, BaseURL: server.URL, APIKey: "sk-test"})
	if err != nil {
		t.Fatal(err)
	}
	if seenPath != "/v1/models" {
		t.Fatalf("path = %q", seenPath)
	}
	if seenAuth != "Bearer sk-test" {
		t.Fatalf("authorization = %q", seenAuth)
	}
	if strings.Join(models, ",") != "alpha,zeta" {
		t.Fatalf("models = %v", models)
	}
}

func TestListModelsAnthropic(t *testing.T) {
	var seenKey, seenVersion, seenPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenKey = r.Header.Get("x-api-key")
		seenVersion = r.Header.Get("anthropic-version")
		seenPath = r.URL.Path
		_, _ = io.WriteString(w, `{"data":[{"id":"claude-one","display_name":"Claude One"}]}`)
	}))
	defer server.Close()
	models, err := ListModels(context.Background(), nil, ModelSource{Kind: KindAnthropic, BaseURL: server.URL, APIKey: "ak"})
	if err != nil {
		t.Fatal(err)
	}
	if seenPath != "/v1/models" || seenKey != "ak" || seenVersion != anthropicVersion {
		t.Fatalf("path=%q key=%q version=%q", seenPath, seenKey, seenVersion)
	}
	if len(models) != 1 || models[0] != "claude-one" {
		t.Fatalf("models = %v", models)
	}
}

func TestListModelsGeminiUsesOpenAIEndpoint(t *testing.T) {
	var seenPath, seenAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenAuth = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, `{"data":[{"id":"models/gemini-2.5-pro"},{"id":"models/gemini-2.5-flash"}]}`)
	}))
	defer server.Close()
	models, err := ListModels(context.Background(), nil, ModelSource{Kind: KindGemini, BaseURL: server.URL + "/v1beta/openai", APIKey: "g-key"})
	if err != nil {
		t.Fatal(err)
	}
	if seenPath != "/v1beta/openai/models" || seenAuth != "Bearer g-key" {
		t.Fatalf("path=%q auth=%q", seenPath, seenAuth)
	}
	if strings.Join(models, ",") != "gemini-2.5-flash,gemini-2.5-pro" {
		t.Fatalf("models = %v", models)
	}
}

func TestListModelsAcceptsModelsArrayFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"models":[{"id":"local-one"},{"id":"local-two"}]}`)
	}))
	defer server.Close()
	models, err := ListModels(context.Background(), nil, ModelSource{Kind: KindOpenAICompatible, BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(models, ",") != "local-one,local-two" {
		t.Fatalf("models = %v", models)
	}
}

func TestListModelsAuthFailureIsRedacted(t *testing.T) {
	const canary = "CANARY-MODEL-KEY"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"`+canary+` rejected"}}`)
	}))
	defer server.Close()
	_, err := ListModels(context.Background(), nil, ModelSource{Kind: KindOpenAICompatible, BaseURL: server.URL, APIKey: canary})
	if CodeOf(err) != CodeAuth {
		t.Fatalf("error = %v, want auth", err)
	}
	if strings.Contains(err.Error(), canary) || strings.Contains(err.Error(), "rejected") {
		t.Fatalf("error leaked a secret or provider body: %q", err.Error())
	}
}

func TestListModelsBadURL(t *testing.T) {
	for _, raw := range []string{"ftp://example.test/v1", "://missing-scheme", "https://user:pass@example.test/v1", "https://example.test/v1?api-version=1"} {
		_, err := ListModels(context.Background(), nil, ModelSource{Kind: KindOpenAICompatible, BaseURL: raw})
		if CodeOf(err) != CodeInvalidRequest {
			t.Fatalf("base %q: error = %v, want invalid_request", raw, err)
		}
	}
}

func TestListModelsMalformedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `<html>not json</html>`)
	}))
	defer server.Close()
	_, err := ListModels(context.Background(), nil, ModelSource{Kind: KindOpenAICompatible, BaseURL: server.URL})
	if CodeOf(err) != CodeInvalidResponse {
		t.Fatalf("error = %v, want invalid_response", err)
	}
}

func TestListModelsSizeLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := strings.Repeat("x", 64<<10)
		for written := 0; written <= maxResponseBytes; written += len(chunk) {
			_, _ = io.WriteString(w, chunk)
		}
	}))
	defer server.Close()
	_, err := ListModels(context.Background(), nil, ModelSource{Kind: KindOpenAICompatible, BaseURL: server.URL})
	if CodeOf(err) != CodeInvalidResponse || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("error = %v, want a size-limit invalid_response", err)
	}
}

func TestListModelsRedirectLimit(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, server.URL+r.URL.Path, http.StatusFound)
	}))
	defer server.Close()
	_, err := ListModels(context.Background(), nil, ModelSource{Kind: KindOpenAICompatible, BaseURL: server.URL})
	if CodeOf(err) != CodeNetwork {
		t.Fatalf("error = %v, want network after the redirect limit", err)
	}
}
