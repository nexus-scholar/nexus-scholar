package workspace

import (
	"context"
	"testing"
)

func settingsString(value string) *string { return &value }

func TestLLMSettingsReadStoredAndEnvironment(t *testing.T) {
	for _, name := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY"} {
		t.Setenv(name, "")
	}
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

	baseURL, err := store.LLMBaseURL(ctx, "anthropic")
	if err != nil || baseURL != "" {
		t.Fatalf("empty base URL = %q, %v", baseURL, err)
	}
	model, err := store.LLMModel(ctx, "anthropic")
	if err != nil || model != "" {
		t.Fatalf("empty model = %q, %v", model, err)
	}
	if key, source := store.ResolveAPIKey(ctx, "anthropic"); key != "" || source != "none" {
		t.Fatalf("empty key = %q, %q", key, source)
	}

	baseURL, model, key := "https://api.example.test", "claude-x", "stored-secret"
	if _, err := store.UpdateSettings(ctx, actor, SettingsPatch{LLM: &LLMPatch{Anthropic: &LLMProviderPatch{
		BaseURL: settingsString(baseURL), Model: settingsString(model), APIKey: settingsString(key),
	}}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.LLMBaseURL(ctx, "anthropic"); got != baseURL {
		t.Fatalf("base URL = %q, want %q", got, baseURL)
	}
	if got, _ := store.LLMModel(ctx, "anthropic"); got != model {
		t.Fatalf("model = %q, want %q", got, model)
	}
	if got, source := store.ResolveAPIKey(ctx, "anthropic"); got != key || source != "stored" {
		t.Fatalf("key = %q, %q, want stored", got, source)
	}

	// The environment fills in only a missing stored key.
	t.Setenv("ANTHROPIC_API_KEY", "env-secret")
	if _, err := store.UpdateSettings(ctx, actor, SettingsPatch{ClearKeys: []string{"llm.anthropic.api_key"}}); err != nil {
		t.Fatal(err)
	}
	if got, source := store.ResolveAPIKey(ctx, "anthropic"); got != "env-secret" || source != "environment" {
		t.Fatalf("key = %q, %q, want environment", got, source)
	}

	// A stored key wins over the environment.
	if _, err := store.UpdateSettings(ctx, actor, SettingsPatch{LLM: &LLMPatch{Anthropic: &LLMProviderPatch{APIKey: settingsString("stored-again")}}}); err != nil {
		t.Fatal(err)
	}
	if got, source := store.ResolveAPIKey(ctx, "anthropic"); got != "stored-again" || source != "stored" {
		t.Fatalf("key = %q, %q, want stored precedence", got, source)
	}

	// Unknown providers are empty rather than an arbitrary settings lookup.
	if got, err := store.LLMBaseURL(ctx, "bogus"); err != nil || got != "" {
		t.Fatalf("unknown base URL = %q, %v", got, err)
	}
	if got, err := store.LLMModel(ctx, "bogus"); err != nil || got != "" {
		t.Fatalf("unknown model = %q, %v", got, err)
	}
	if got, source := store.ResolveAPIKey(ctx, "bogus"); got != "" || source != "none" {
		t.Fatalf("unknown key = %q, %q", got, source)
	}
}
