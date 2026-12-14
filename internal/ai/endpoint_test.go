package ai

import "testing"

func TestNormalizeBaseURL(t *testing.T) {
	const openAIFallback = "https://api.openai.com/v1"
	cases := []struct{ name, raw, fallback, want string }{
		{"empty uses fallback", "", openAIFallback, openAIFallback},
		{"bare host gains v1", "https://api.openai.com", openAIFallback, "https://api.openai.com/v1"},
		{"existing v1 preserved", "https://api.openai.com/v1", openAIFallback, "https://api.openai.com/v1"},
		{"trailing slash trimmed", "https://api.openai.com/v1/", openAIFallback, "https://api.openai.com/v1"},
		{"openrouter keeps v1", "https://openrouter.ai/api/v1", openAIFallback, "https://openrouter.ai/api/v1"},
		{"gemini keeps v1beta openai", "https://generativelanguage.googleapis.com/v1beta/openai/", openAIFallback, "https://generativelanguage.googleapis.com/v1beta/openai"},
		{"local runtime gains v1", "http://127.0.0.1:11434", openAIFallback, "http://127.0.0.1:11434/v1"},
		{"path without version gains v1", "https://opencode.ai/inference/go", openAIFallback, "https://opencode.ai/inference/go/v1"},
		{"invalid url left alone", "not a url", openAIFallback, "not a url"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := normalizeBaseURL(testCase.raw, testCase.fallback); got != testCase.want {
				t.Fatalf("normalizeBaseURL(%q) = %q, want %q", testCase.raw, got, testCase.want)
			}
		})
	}
}

func TestHasVersionSegment(t *testing.T) {
	cases := map[string]bool{
		"":               false,
		"/v1":            true,
		"/v1/":           true,
		"/v1beta/openai": true,
		"/api/v1":        true,
		"/openai":        false,
		"/inference/go":  false,
		"/version":       false,
		"/v2alpha1":      true,
	}
	for path, want := range cases {
		if got := hasVersionSegment(path); got != want {
			t.Fatalf("hasVersionSegment(%q) = %v, want %v", path, got, want)
		}
	}
}
