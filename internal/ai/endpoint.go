package ai

import (
	"net/url"
	"regexp"
	"strings"
)

var versionSegment = regexp.MustCompile(`^v[0-9]+[a-z0-9]*$`)

// hasVersionSegment reports whether a path already names an API version root,
// so appending /v1 would duplicate it. Gemini's OpenAI endpoint
// (/v1beta/openai) and OpenRouter (/api/v1) both qualify.
func hasVersionSegment(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if versionSegment.MatchString(strings.ToLower(segment)) {
			return true
		}
	}
	return false
}

// normalizeBaseURL trims trailing slashes and appends /v1 only when the parsed
// base URL has no version segment yet. A malformed URL is returned trimmed and
// unchanged so the request builder can report a typed invalid_request error.
func normalizeBaseURL(raw, fallback string) string {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	if base == "" {
		base = fallback
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" {
		return base
	}
	if !hasVersionSegment(parsed.Path) {
		parsed.Path = strings.TrimRight(parsed.Path, "/") + "/v1"
	}
	return strings.TrimRight(parsed.String(), "/")
}
