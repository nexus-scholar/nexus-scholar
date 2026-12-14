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

type aiStatusBody struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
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
		_, _ = io.WriteString(w, `{"model":"probe-model","choices":[{"message":{"content":"OK"},"finish_reason":"stop"}]}`)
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
	put := func(payload any) (int, []byte) {
		t.Helper()
		headers := headersFor(h, t)
		headers["Content-Type"] = "application/json"
		raw, _ := json.Marshal(payload)
		return h.request(t, "PUT", "/api/v1/research/settings", string(raw), headers)
	}
	get := func() settingsWithAI {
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
	testConnection := func() (int, []byte, providerTestBody) {
		t.Helper()
		status, body := h.request(t, "POST", "/api/v1/research/settings/provider-tests", "{}", headersFor(h, t))
		var result providerTestBody
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatalf("decode provider test: %v %s", err, body)
		}
		return status, body, result
	}

	// Nothing configured: unavailable with a reason and no provider identity.
	view := get()
	if view.AI.Available || view.AI.Reason == "" || view.AI.Provider != "" || view.AI.Model != "" {
		t.Fatalf("unconfigured status: %+v", view.AI)
	}
	if hits.Load() != 0 {
		t.Fatalf("unconfigured status made a provider call")
	}

	// A complete profile is reported without contacting the provider.
	status, body := put(map[string]any{"llm": map[string]any{"openai_compatible": map[string]any{
		"base_url": server.URL, "model": "probe-model", "api_key": canaryAIKey,
	}}})
	if status != http.StatusOK || strings.Contains(string(body), canaryAIKey) {
		t.Fatalf("PUT profile: %d %s", status, body)
	}
	view = get()
	if !view.AI.Available || view.AI.Provider != "openai_compatible" || view.AI.Model != "probe-model" || view.AI.Reason != "" {
		t.Fatalf("configured status: %+v", view.AI)
	}
	if hits.Load() != 0 {
		t.Fatalf("status check made a provider call")
	}

	// The explicit test probes the saved profile and reports latency.
	status, body, probe := testConnection()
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
	status, body = put(map[string]any{"llm": map[string]any{"openai_compatible": map[string]any{
		"base_url": authServer.URL, "model": "probe-model", "api_key": canaryAIKey,
	}}})
	if status != http.StatusOK {
		t.Fatalf("PUT auth profile: %d %s", status, body)
	}
	status, body, probe = testConnection()
	if status != http.StatusOK || probe.Available || probe.Error == nil || probe.Error.Code != "auth" || probe.Provider != "openai_compatible" || probe.Model != "probe-model" {
		t.Fatalf("auth failure: %d %s", status, body)
	}
	if strings.Contains(string(body), canaryAIKey) || strings.Contains(string(body), canaryProviderOutput) {
		t.Fatalf("auth failure leaked a secret or provider body: %s", body)
	}

	// A model without a key is incomplete: unavailable, and never dialed.
	status, body = put(map[string]any{
		"clear_keys": []string{"llm.openai_compatible.api_key"},
		"llm":        map[string]any{"openai_compatible": map[string]any{"base_url": server.URL, "model": "probe-model"}},
	})
	if status != http.StatusOK {
		t.Fatalf("PUT incomplete profile: %d %s", status, body)
	}
	view = get()
	if view.AI.Available || !strings.Contains(view.AI.Reason, "without an API key") || view.AI.Provider != "" || view.AI.Model != "" {
		t.Fatalf("incomplete status: %+v", view.AI)
	}
	before := hits.Load()
	status, body, probe = testConnection()
	if status != http.StatusOK || probe.Available || probe.Error == nil || probe.Error.Code != "not_configured" {
		t.Fatalf("incomplete provider test: %d %s", status, body)
	}
	if hits.Load() != before {
		t.Fatalf("incomplete profile made a provider call")
	}

	// The test endpoint needs a local session like every other settings route.
	anon := startResearchHTTP(t, store, actor)
	defer anon.close()
	if status, _ := anon.request(t, "POST", "/api/v1/research/settings/provider-tests", "{}", nil); status != http.StatusUnauthorized && status != http.StatusForbidden && status != 419 {
		t.Fatalf("anonymous provider test: %d", status)
	}
}
