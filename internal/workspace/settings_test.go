package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func settingsString(value string) *string { return &value }

func clearAIEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(name, "")
	}
}

func rawSetting(t *testing.T, store *Store, key, value string) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := store.db.Exec(`INSERT INTO installation_settings(key,value,updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`, key, value, now); err != nil {
		t.Fatal(err)
	}
}

func rawSettingValue(t *testing.T, store *Store, key string) string {
	t.Helper()
	var value string
	if err := store.db.QueryRow(`SELECT value FROM installation_settings WHERE key=?`, key).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestAIConnectionsMigrateLegacyProfilesOnce(t *testing.T) {
	clearAIEnv(t)
	ctx := context.Background()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	rawSetting(t, store, "llm.openai_compatible.base_url", "https://legacy.example.test/v1")
	rawSetting(t, store, "llm.openai_compatible.model", "gpt-legacy")
	rawSetting(t, store, "llm.openai_compatible.api_key", "legacy-openai-key")
	rawSetting(t, store, "llm.anthropic.model", "claude-legacy")
	rawSetting(t, store, "llm.anthropic.api_key", "legacy-anthropic-key")
	rawSetting(t, store, "llm.gemini.model", "gemini-legacy")
	t.Setenv("GEMINI_API_KEY", "env-gemini-key")

	connections, active, err := store.AIConnections(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(connections) != 3 {
		t.Fatalf("connections = %+v", connections)
	}
	wantIDs := []string{"legacy-openai-compatible", "legacy-anthropic", "legacy-gemini"}
	wantNames := []string{"OpenAI-compatible", "Anthropic", "Gemini"}
	for i, item := range connections {
		if item.ID != wantIDs[i] || item.Name != wantNames[i] {
			t.Fatalf("connection %d = %+v", i, item)
		}
	}
	if active != "legacy-openai-compatible" {
		t.Fatalf("active = %q", active)
	}
	if connections[2].BaseURL != "" || connections[2].Model != "gemini-legacy" {
		t.Fatalf("gemini connection = %+v", connections[2])
	}
	if key, source := store.ResolveConnectionAPIKey(ctx, "legacy-gemini"); key != "env-gemini-key" || source != "environment" {
		t.Fatalf("gemini key = %q, %q", key, source)
	}

	// The migration is idempotent and leaves the legacy keys in place.
	again, _, err := store.AIConnections(ctx)
	if err != nil || len(again) != 3 {
		t.Fatalf("second read = %+v, %v", again, err)
	}
	if rawSettingValue(t, store, "llm.anthropic.api_key") != "legacy-anthropic-key" {
		t.Fatal("migration deleted a legacy key")
	}

	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	view, err := store.GetSettings(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.AI.Connections) != 3 || view.AI.ActiveID != active {
		t.Fatalf("view = %+v", view.AI)
	}
	if view.AI.Connections[0].APIKey.Source != "stored" || view.AI.Connections[2].APIKey.Source != "environment" {
		t.Fatalf("key statuses = %+v", view.AI.Connections)
	}
	encoded, _ := json.Marshal(view)
	for _, canary := range []string{"legacy-openai-key", "legacy-anthropic-key", "env-gemini-key"} {
		if strings.Contains(string(encoded), canary) {
			t.Fatalf("settings view leaked %q", canary)
		}
	}

	// Deleting every connection does not resurrect the legacy profiles.
	for _, item := range connections {
		if _, err := store.DeleteAIConnection(ctx, actor, item.ID); err != nil {
			t.Fatal(err)
		}
	}
	after, activeAfter, err := store.AIConnections(ctx)
	if err != nil || len(after) != 0 || activeAfter != "" {
		t.Fatalf("after delete all = %+v, %q, %v", after, activeAfter, err)
	}
}

func TestAIConnectionsCRUDAndMasking(t *testing.T) {
	clearAIEnv(t)
	ctx := context.Background()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const canary = "CANARY-CONNECTION-KEY-006"
	view, err := store.UpsertAIConnection(ctx, actor, AIConnectionInput{
		Name: "Work OpenAI", Kind: "openai_compatible", BaseURL: "https://api.example.test/v1", Model: "model-one", APIKey: settingsString(canary),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.AI.Connections) != 1 {
		t.Fatalf("connections = %+v", view.AI.Connections)
	}
	created := view.AI.Connections[0]
	if created.ID == "" || view.AI.ActiveID != created.ID || created.APIKey.Source != "stored" || !created.APIKey.Configured {
		t.Fatalf("created = %+v active=%q", created, view.AI.ActiveID)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), canary) {
		t.Fatalf("view leaked the connection key: %s", encoded)
	}
	if key, source := store.ResolveConnectionAPIKey(ctx, created.ID); key != canary || source != "stored" {
		t.Fatalf("resolved key = %q, %q", key, source)
	}

	// A blank key on update keeps the saved one; the model changes.
	view, err = store.UpsertAIConnection(ctx, actor, AIConnectionInput{
		ID: created.ID, Name: "Work OpenAI Renamed", Kind: "openai_compatible", BaseURL: "https://api.example.test/v1", Model: "model-two", APIKey: settingsString("   "),
	})
	if err != nil {
		t.Fatal(err)
	}
	if view.AI.Connections[0].Model != "model-two" || view.AI.Connections[0].APIKey.Source != "stored" {
		t.Fatalf("after blank-key update = %+v", view.AI.Connections[0])
	}
	if key, _ := store.ResolveConnectionAPIKey(ctx, created.ID); key != canary {
		t.Fatalf("blank key changed the saved key: %q", key)
	}

	// clear_api_key removes it and the per-kind environment takes over.
	t.Setenv("OPENAI_API_KEY", "env-openai-key")
	view, err = store.UpsertAIConnection(ctx, actor, AIConnectionInput{
		ID: created.ID, Name: "Work OpenAI Renamed", Kind: "openai_compatible", BaseURL: "https://api.example.test/v1", Model: "model-two", ClearAPIKey: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if view.AI.Connections[0].APIKey.Source != "environment" {
		t.Fatalf("after clear = %+v", view.AI.Connections[0])
	}
	if key, source := store.ResolveConnectionAPIKey(ctx, created.ID); key != "env-openai-key" || source != "environment" {
		t.Fatalf("env key = %q, %q", key, source)
	}

	// A second connection can be activated, and deleting it falls back.
	view, err = store.UpsertAIConnection(ctx, actor, AIConnectionInput{Name: "Local Ollama", Kind: "openai_compatible", BaseURL: "http://127.0.0.1:11434/v1", Model: "llama3.2"})
	if err != nil {
		t.Fatal(err)
	}
	second := view.AI.Connections[1]
	view, err = store.ActivateAIConnection(ctx, actor, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if view.AI.ActiveID != second.ID {
		t.Fatalf("active = %q", view.AI.ActiveID)
	}
	view, err = store.DeleteAIConnection(ctx, actor, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.AI.Connections) != 1 || view.AI.ActiveID != created.ID {
		t.Fatalf("after delete active = %+v", view.AI)
	}
	if _, err := store.DeleteAIConnection(ctx, actor, "missing"); !errors.Is(err, ErrAIConnectionNotFound) {
		t.Fatalf("delete missing = %v", err)
	}
	if _, err := store.ActivateAIConnection(ctx, actor, "missing"); !errors.Is(err, ErrAIConnectionNotFound) {
		t.Fatalf("activate missing = %v", err)
	}
	if _, err := store.UpsertAIConnection(ctx, actor, AIConnectionInput{ID: "missing", Name: "X", Kind: "openai_compatible"}); !errors.Is(err, ErrAIConnectionNotFound) {
		t.Fatalf("update missing = %v", err)
	}
}

func TestAIConnectionsValidationAndLimits(t *testing.T) {
	clearAIEnv(t)
	ctx := context.Background()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		input AIConnectionInput
		field string
	}{
		{"empty name", AIConnectionInput{Kind: "openai_compatible"}, "ai.connections.name"},
		{"long name", AIConnectionInput{Name: strings.Repeat("n", 81), Kind: "openai_compatible"}, "ai.connections.name"},
		{"control name", AIConnectionInput{Name: "bad\x00name", Kind: "openai_compatible"}, "ai.connections.name"},
		{"unknown kind", AIConnectionInput{Name: "X", Kind: "telepathy"}, "ai.connections.kind"},
		{"bad scheme", AIConnectionInput{Name: "X", Kind: "openai_compatible", BaseURL: "ftp://example.test"}, "ai.connections.base_url"},
		{"query base URL", AIConnectionInput{Name: "X", Kind: "openai_compatible", BaseURL: "https://example.test/v1?api-version=1"}, "ai.connections.base_url"},
		{"no host", AIConnectionInput{Name: "X", Kind: "openai_compatible", BaseURL: "https://"}, "ai.connections.base_url"},
		{"credentials in URL", AIConnectionInput{Name: "X", Kind: "openai_compatible", BaseURL: "https://user:pass@example.test"}, "ai.connections.base_url"},
		{"long model", AIConnectionInput{Name: "X", Kind: "openai_compatible", Model: strings.Repeat("m", 121)}, "ai.connections.model"},
		{"long key", AIConnectionInput{Name: "X", Kind: "openai_compatible", APIKey: settingsString(strings.Repeat("k", 513))}, "ai.connections.api_key"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := store.UpsertAIConnection(ctx, actor, testCase.input)
			var validation *SettingsValidationError
			if !errors.As(err, &validation) || validation.Field != testCase.field {
				t.Fatalf("error = %v, want field %q", err, testCase.field)
			}
		})
	}

	// http is accepted for a non-loopback host so LAN model servers work.
	if _, err := store.UpsertAIConnection(ctx, actor, AIConnectionInput{Name: "LAN", Kind: "openai_compatible", BaseURL: "http://192.168.1.20:8000/v1", Model: "m"}); err != nil {
		t.Fatalf("http LAN base URL: %v", err)
	}
	// Names are unique, case-insensitively.
	_, err = store.UpsertAIConnection(ctx, actor, AIConnectionInput{Name: "lan", Kind: "openai_compatible", Model: "m"})
	var validation *SettingsValidationError
	if !errors.As(err, &validation) || validation.Field != "ai.connections.name" {
		t.Fatalf("duplicate name = %v", err)
	}

	for i := 1; i < MaxAIConnections; i++ {
		if _, err := store.UpsertAIConnection(ctx, actor, AIConnectionInput{Name: "Connection " + string(rune('A'+i)), Kind: "openai_compatible", Model: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	_, err = store.UpsertAIConnection(ctx, actor, AIConnectionInput{Name: "One too many", Kind: "openai_compatible", Model: "m"})
	if !errors.As(err, &validation) || validation.Field != "ai.connections" {
		t.Fatalf("limit = %v", err)
	}
}

func TestAIConnectionKindChangeClearsKey(t *testing.T) {
	clearAIEnv(t)
	ctx := context.Background()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	view, err := store.UpsertAIConnection(ctx, actor, AIConnectionInput{Name: "Switch", Kind: "openai_compatible", Model: "m", APIKey: settingsString("openai-key")})
	if err != nil {
		t.Fatal(err)
	}
	id := view.AI.Connections[0].ID
	view, err = store.UpsertAIConnection(ctx, actor, AIConnectionInput{ID: id, Name: "Switch", Kind: "anthropic", Model: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if view.AI.Connections[0].APIKey.Configured {
		t.Fatalf("kind change kept the old key: %+v", view.AI.Connections[0])
	}
	if key, source := store.ResolveConnectionAPIKey(ctx, id); key != "" || source != "none" {
		t.Fatalf("key after kind change = %q, %q", key, source)
	}
}

func TestAIConnectionKeyStatusPerKind(t *testing.T) {
	clearAIEnv(t)
	ctx := context.Background()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "anthropic-env")
	view, err := store.UpsertAIConnection(ctx, actor, AIConnectionInput{Name: "Claude", Kind: "anthropic", Model: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if view.AI.Connections[0].APIKey.Source != "environment" {
		t.Fatalf("anthropic status = %+v", view.AI.Connections[0].APIKey)
	}
	if key, source := store.ResolveConnectionAPIKey(ctx, view.AI.Connections[0].ID); key != "anthropic-env" || source != "environment" {
		t.Fatalf("anthropic key = %q, %q", key, source)
	}
}
