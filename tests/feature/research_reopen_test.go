package feature_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"app/internal/workspace"
)

func TestResearchReopenReissuesALaunch(t *testing.T) {
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)

	if status, body := h.request(t, http.MethodGet, "/research/reopen", "", nil); status != http.StatusOK {
		t.Fatalf("reopen page: %d %s", status, body)
	}
	reopen, err := url.Parse(h.boundary.ReopenURL())
	if err != nil {
		t.Fatal(err)
	}
	if reopen.Fragment == "" {
		t.Fatal("reopen URL has no secret fragment")
	}
	headers := map[string]string{
		"Origin":         h.server.URL,
		"X-Nexus-Reopen": reopen.Fragment,
		"X-XSRF-TOKEN":   h.csrf(t),
	}
	if status, body := h.request(t, http.MethodPost, "/research/reopen/exchange", "",
		map[string]string{"Origin": h.server.URL, "X-Nexus-Reopen": "wrong", "X-XSRF-TOKEN": h.csrf(t)}); status != http.StatusForbidden {
		t.Fatalf("wrong reopen secret: %d %s", status, body)
	}
	status, body := h.request(t, http.MethodPost, "/research/reopen/exchange", "", headers)
	if status != http.StatusOK {
		t.Fatalf("reopen exchange: %d %s", status, body)
	}
	var launch struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(body, &launch); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(launch.URL, h.server.URL+"/research/launch#") {
		t.Fatalf("launch URL = %q, want one for %s", launch.URL, h.server.URL)
	}
}
