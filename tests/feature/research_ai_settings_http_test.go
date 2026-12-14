package feature_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"app/internal/ai"
	"app/internal/workspace"
)

const (
	canaryAIKey          = "CANARY-AI-KEY-004"
	canaryProviderOutput = "CANARY-PROVIDER-BODY-005"
)

type aiConnectionBody struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	APIKey  struct {
		Configured bool   `json:"configured"`
		Source     string `json:"source"`
	} `json:"api_key"`
}

type aiStatusBody struct {
	Connections []aiConnectionBody `json:"connections"`
	ActiveID    string             `json:"active_id"`
	Available   bool               `json:"available"`
	Reason      string             `json:"reason"`
	Provider    string             `json:"provider"`
	Model       string             `json:"model"`
}

type settingsWithAI struct {
	workspace.SettingsView
	AI aiStatusBody `json:"ai"`
}

type providerTestBody struct {
	Available bool   `json:"available"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	LatencyMS int64  `json:"latency_ms"`
	Error     *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type modelDiscoveryBody struct {
	Models []string `json:"models"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func TestResearchAISettingsHTTP(t *testing.T) {
	clearSettingsEnv(t)
	ctx := context.Background()
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var hits atomic.Int32
	var seenAuth atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		seenAuth.Store(r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/models"):
			_, _ = io.WriteString(w, `{"data":[{"id":"model-b"},{"id":"model-a"}]}`)
		default:
			_, _ = io.WriteString(w, `{"model":"probe-model","choices":[{"message":{"content":"OK"},"finish_reason":"stop"}]}`)
		}
	}))
	defer server.Close()
	authServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"`+canaryProviderOutput+`"}}`)
	}))
	defer authServer.Close()

	h := startResearchHTTP(t, store, actor)
	h.login(t)
	jsonHeaders := func() map[string]string {
		headers := headersFor(h, t)
		headers["Content-Type"] = "application/json"
		return headers
	}
	requestJSON := func(method, path string, payload any) (int, []byte) {
		t.Helper()
		raw, _ := json.Marshal(payload)
		return h.request(t, method, path, string(raw), jsonHeaders())
	}
	getSettings := func() settingsWithAI {
		t.Helper()
		status, body := h.request(t, "GET", "/api/v1/research/settings", "", headersFor(h, t))
		if status != http.StatusOK {
			t.Fatalf("GET settings: %d %s", status, body)
		}
		var view settingsWithAI
		if err := json.Unmarshal(body, &view); err != nil {
			t.Fatal(err)
		}
		return view
	}
	saveConnection := func(payload map[string]any) settingsWithAI {
		t.Helper()
		status, body := requestJSON("PUT", "/api/v1/research/settings/ai/connections", payload)
		if status != http.StatusOK {
			t.Fatalf("PUT connection: %d %s", status, body)
		}
		if strings.Contains(string(body), canaryAIKey) {
			t.Fatalf("PUT connection leaked a key: %s", body)
		}
		var view settingsWithAI
		if err := json.Unmarshal(body, &view); err != nil {
			t.Fatal(err)
		}
		return view
	}
	testConnection := func(id string) (int, []byte, providerTestBody) {
		t.Helper()
		status, body := requestJSON("POST", "/api/v1/research/settings/provider-tests", map[string]any{"id": id})
		var result providerTestBody
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatalf("decode provider test: %v %s", err, body)
		}
		return status, body, result
	}
	discover := func(payload map[string]any) (int, []byte, modelDiscoveryBody) {
		t.Helper()
		status, body := requestJSON("POST", "/api/v1/research/settings/ai/models", payload)
		var result modelDiscoveryBody
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatalf("decode model discovery: %v %s", err, body)
		}
		return status, body, result
	}

	// The preset catalog is server-owned metadata.
	status, body := h.request(t, "GET", "/api/v1/research/settings/ai/providers", "", headersFor(h, t))
	if status != http.StatusOK {
		t.Fatalf("GET providers: %d %s", status, body)
	}
	var catalog struct {
		Items []ai.Preset `json:"items"`
	}
	if err := json.Unmarshal(body, &catalog); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, preset := range catalog.Items {
		ids[preset.ID] = true
		if preset.Label == "" || preset.Group == "" || !ai.KnownKind(preset.Kind) {
			t.Fatalf("bad preset: %+v", preset)
		}
	}
	for _, want := range []string{"openai", "anthropic", "gemini", "opencode-go", "openrouter", "groq", "together", "xai", "ollama", "lm-studio", "vllm", "azure-openai", "aws-bedrock", "google-vertex", "custom"} {
		if !ids[want] {
			t.Fatalf("catalog missing %q", want)
		}
	}

	// Nothing configured: unavailable with a reason and no connection.
	view := getSettings()
	if view.AI.Available || view.AI.Reason == "" || len(view.AI.Connections) != 0 || view.AI.ActiveID != "" {
		t.Fatalf("unconfigured status: %+v", view.AI)
	}
	if hits.Load() != 0 {
		t.Fatalf("unconfigured status made a provider call")
	}

	// A saved connection is reported without contacting the provider.
	view = saveConnection(map[string]any{"name": "Work OpenAI", "kind": "openai_compatible", "base_url": server.URL, "model": "probe-model", "api_key": canaryAIKey})
	if len(view.AI.Connections) != 1 || view.AI.ActiveID != view.AI.Connections[0].ID {
		t.Fatalf("after create: %+v", view.AI)
	}
	first := view.AI.Connections[0]
	if !first.APIKey.Configured || first.APIKey.Source != "stored" || first.Name != "Work OpenAI" || first.Model != "probe-model" {
		t.Fatalf("first connection: %+v", first)
	}
	if !view.AI.Available || view.AI.Provider != "openai_compatible" || view.AI.Model != "probe-model" {
		t.Fatalf("configured status: %+v", view.AI)
	}
	if hits.Load() != 0 {
		t.Fatalf("status check made a provider call")
	}

	// Invalid connection fields are a 422 naming the field.
	status, body = requestJSON("PUT", "/api/v1/research/settings/ai/connections", map[string]any{"name": "Bad", "kind": "telepathy"})
	if status != http.StatusUnprocessableEntity || !strings.Contains(string(body), "ai.connections.kind") {
		t.Fatalf("invalid connection: %d %s", status, body)
	}

	// A second connection can be created and activated.
	view = saveConnection(map[string]any{"name": "Broken Auth", "kind": "openai_compatible", "base_url": authServer.URL, "model": "auth-model", "api_key": canaryAIKey})
	second := view.AI.Connections[1]
	status, body = h.request(t, "POST", "/api/v1/research/settings/ai/connections/"+second.ID+"/activation", "{}", headersFor(h, t))
	if status != http.StatusOK {
		t.Fatalf("activate: %d %s", status, body)
	}
	if err := json.Unmarshal(body, &view); err != nil {
		t.Fatal(err)
	}
	if view.AI.ActiveID != second.ID {
		t.Fatalf("active = %q, want %q", view.AI.ActiveID, second.ID)
	}

	// The explicit test targets one saved connection and reports latency.
	status, body, probe := testConnection(first.ID)
	if status != http.StatusOK || !probe.Available || probe.Provider != "openai_compatible" || probe.Model != "probe-model" || probe.Error != nil {
		t.Fatalf("provider test: %d %s", status, body)
	}
	if probe.LatencyMS < 0 || probe.LatencyMS >= ai.ProbeTimeout.Milliseconds() {
		t.Fatalf("provider test latency: %d", probe.LatencyMS)
	}
	if hits.Load() != 1 || seenAuth.Load() != "Bearer "+canaryAIKey {
		t.Fatalf("provider test call: hits=%d auth=%v", hits.Load(), seenAuth.Load())
	}

	// A refused credential is a 200 result with the auth code and no secrets.
	status, body, probe = testConnection(second.ID)
	if status != http.StatusOK || probe.Available || probe.Error == nil || probe.Error.Code != "auth" || probe.Provider != "openai_compatible" || probe.Model != "auth-model" {
		t.Fatalf("auth failure: %d %s", status, body)
	}
	if strings.Contains(string(body), canaryAIKey) || strings.Contains(string(body), canaryProviderOutput) {
		t.Fatalf("auth failure leaked a secret or provider body: %s", body)
	}

	// Model discovery against a saved connection reuses its stored key.
	status, body, discovered := discover(map[string]any{"id": first.ID})
	if status != http.StatusOK || discovered.Error != nil || strings.Join(discovered.Models, ",") != "model-a,model-b" {
		t.Fatalf("discovery: %d %s", status, body)
	}
	if seenAuth.Load() != "Bearer "+canaryAIKey {
		t.Fatalf("discovery auth = %v", seenAuth.Load())
	}

	// Auth failure is redacted.
	status, body, discovered = discover(map[string]any{"id": second.ID})
	if status != http.StatusOK || discovered.Error == nil || discovered.Error.Code != "auth" || len(discovered.Models) != 0 {
		t.Fatalf("discovery auth failure: %d %s", status, body)
	}
	if strings.Contains(string(body), canaryAIKey) || strings.Contains(string(body), canaryProviderOutput) {
		t.Fatalf("discovery leaked a secret or provider body: %s", body)
	}

	// A bad draft URL is a typed error in the result, not a request error.
	status, body, discovered = discover(map[string]any{"kind": "openai_compatible", "base_url": "ftp://example.test", "api_key": canaryAIKey})
	if status != http.StatusOK || discovered.Error == nil || discovered.Error.Code != "invalid_request" {
		t.Fatalf("discovery bad URL: %d %s", status, body)
	}
	if strings.Contains(string(body), canaryAIKey) {
		t.Fatalf("bad URL leaked a key: %s", body)
	}

	// A blank key on update keeps the saved one; clearing falls back to env.
	view = saveConnection(map[string]any{"id": first.ID, "name": "Work OpenAI", "kind": "openai_compatible", "base_url": server.URL, "model": "probe-model-2", "api_key": "  "})
	if view.AI.Connections[0].APIKey.Source != "stored" || view.AI.Connections[0].Model != "probe-model-2" {
		t.Fatalf("after blank-key update: %+v", view.AI.Connections[0])
	}
	t.Setenv("OPENAI_API_KEY", "env-openai-key")
	view = saveConnection(map[string]any{"id": first.ID, "name": "Work OpenAI", "kind": "openai_compatible", "base_url": server.URL, "model": "probe-model-2", "clear_api_key": true})
	if view.AI.Connections[0].APIKey.Source != "environment" {
		t.Fatalf("after clear: %+v", view.AI.Connections[0])
	}
	t.Setenv("OPENAI_API_KEY", "")

	// Deleting the active connection activates the remaining one.
	status, body = h.request(t, "DELETE", "/api/v1/research/settings/ai/connections/"+second.ID, "", headersFor(h, t))
	if status != http.StatusOK {
		t.Fatalf("delete: %d %s", status, body)
	}
	if err := json.Unmarshal(body, &view); err != nil {
		t.Fatal(err)
	}
	if len(view.AI.Connections) != 1 || view.AI.ActiveID != first.ID {
		t.Fatalf("after delete: %+v", view.AI)
	}

	// The connection routes need a local session like every other settings route.
	anon := startResearchHTTP(t, store, actor)
	defer anon.close()
	if status, _ := anon.request(t, "PUT", "/api/v1/research/settings/ai/connections", "{}", map[string]string{"Content-Type": "application/json"}); status != http.StatusUnauthorized && status != http.StatusForbidden && status != 419 {
		t.Fatalf("anonymous connection write: %d", status)
	}
}
