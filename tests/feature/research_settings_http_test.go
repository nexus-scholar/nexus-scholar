package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"app/internal/workspace"
)

const canaryOpenAlex = "CANARY-OPENALEX-SECRET-001"

func clearSettingsEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"SCHOLAR_MAILTO", "SCHOLAR_OPENALEX_KEY", "SCHOLAR_S2_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(name, "")
	}
}

func TestResearchSettingsHTTP(t *testing.T) {
	clearSettingsEnv(t)
	ctx := context.Background()
	root := t.TempDir()
	store, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := store.Create(ctx, actor, "settings-ws", "Settings WS")
	if err != nil {
		t.Fatal(err)
	}

	h := startResearchHTTP(t, store, actor)
	h.login(t)

	put := func(payload any) (int, []byte) {
		t.Helper()
		hdrs := headersFor(h, t)
		hdrs["Content-Type"] = "application/json"
		raw, _ := json.Marshal(payload)
		return h.request(t, "PUT", "/api/v1/research/settings", string(raw), hdrs)
	}
	get := func() (int, []byte) {
		t.Helper()
		return h.request(t, "GET", "/api/v1/research/settings", "", headersFor(h, t))
	}

	// Defaults: nothing configured, no env, no connections.
	status, body := get()
	if status != 200 {
		t.Fatalf("GET defaults: %d %s", status, body)
	}
	var view workspace.SettingsView
	if err := json.Unmarshal(body, &view); err != nil {
		t.Fatal(err)
	}
	if view.ContactEmail != "" || view.Discovery.OpenAlexAPIKey.Configured || view.Discovery.OpenAlexAPIKey.Source != "none" ||
		view.General.DefaultSeat != "" || len(view.AI.Connections) != 0 || view.AI.ActiveID != "" {
		t.Fatalf("defaults: %+v", view)
	}

	// Set email + OpenAlex key + default seat.
	status, body = put(map[string]any{
		"contact_email": "researcher@example.org",
		"discovery":     map[string]any{"openalex_api_key": canaryOpenAlex},
		"general":       map[string]any{"default_seat": "Researcher A"},
	})
	if status != 200 {
		t.Fatalf("PUT: %d %s", status, body)
	}
	if strings.Contains(string(body), canaryOpenAlex) {
		t.Fatalf("PUT response leaked a key: %s", body)
	}
	status, body = get()
	if status != 200 || strings.Contains(string(body), canaryOpenAlex) {
		t.Fatalf("GET after PUT: %d %s", status, body)
	}
	_ = json.Unmarshal(body, &view)
	if view.ContactEmail != "researcher@example.org" ||
		!view.Discovery.OpenAlexAPIKey.Configured || view.Discovery.OpenAlexAPIKey.Source != "stored" ||
		view.General.DefaultSeat != "Researcher A" {
		t.Fatalf("view after PUT: %+v body=%s", view, body)
	}
	// Server-internal resolution sees stored values (never over HTTP).
	if value, source := store.ResolveAPIKey(ctx, "openalex"); value != canaryOpenAlex || source != "stored" {
		t.Fatalf("resolve openalex: %q %s", value, source)
	}

	// Backup isolation: settings (canary keys) live in the catalog DB, so a
	// workspace backup taken after setting keys must not contain them. The
	// backup package is only manifest + workspace.sqlite.
	backup, err := store.Backup(ctx, actor, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(backup.Data, []byte(canaryOpenAlex)) {
		t.Fatalf("backup bytes contain a settings canary key")
	}

	// Blank key fields leave keys unchanged.
	status, body = put(map[string]any{"discovery": map[string]any{"openalex_api_key": ""}})
	if status != 200 {
		t.Fatalf("PUT blank keys: %d %s", status, body)
	}
	if value, _ := store.ResolveAPIKey(ctx, "openalex"); value != canaryOpenAlex {
		t.Fatalf("blank openalex changed key: %q", value)
	}

	// clear_keys removes saved keys.
	status, body = put(map[string]any{"clear_keys": []string{"discovery.openalex_api_key"}})
	if status != 200 {
		t.Fatalf("PUT clear_keys: %d %s", status, body)
	}
	status, body = get()
	_ = json.Unmarshal(body, &view)
	if view.Discovery.OpenAlexAPIKey.Configured {
		t.Fatalf("after clear: %+v", view)
	}

	// Unknown clear key -> 422 clear_keys.
	status, body = put(map[string]any{"clear_keys": []string{"llm.bogus.api_key"}})
	if status != http.StatusUnprocessableEntity || !strings.Contains(string(body), "clear_keys") {
		t.Fatalf("bogus clear key: %d %s", status, body)
	}

	// SCHOLAR_MAILTO fallback for an unset stored email.
	t.Setenv("SCHOLAR_MAILTO", "envmail@example.org")
	status, body = put(map[string]any{"contact_email": ""})
	if status != 200 {
		t.Fatalf("PUT clear email: %d %s", status, body)
	}
	_ = json.Unmarshal(body, &view)
	if view.ContactEmail != "envmail@example.org" {
		t.Fatalf("SCHOLAR_MAILTO fallback: %+v", view)
	}
	t.Setenv("SCHOLAR_MAILTO", "")

	// Validation: bad email 422 field contact_email.
	status, body = put(map[string]any{"contact_email": "not-an-email"})
	if status != http.StatusUnprocessableEntity || !strings.Contains(string(body), "contact_email") {
		t.Fatalf("bad email: %d %s", status, body)
	}
	// Unknown JSON field rejected.
	status, body = put(map[string]any{"bogus_field": "x"})
	if status != http.StatusBadRequest {
		t.Fatalf("unknown field: %d %s", status, body)
	}

	// Unauthenticated -> 401 (fresh client, no session).
	anon := startResearchHTTP(t, store, actor)
	status, _ = anon.request(t, "GET", "/api/v1/research/settings", "", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("anon GET: %d", status)
	}
	anon.close()
}
