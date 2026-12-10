package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"app/internal/workspace"
)

func TestResearchLandingRequiresLocalSession(t *testing.T) {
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

	if status, body := h.request(t, http.MethodGet, "/research", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated landing: %d %s", status, body)
	}

	h.login(t)
	req, err := http.NewRequest(http.MethodGet, h.server.URL+"/research", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Inertia", "true")
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode == http.StatusConflict {
		version := resp.Header.Get("X-Inertia-Version")
		resp.Body.Close()
		req.Header.Set("X-Inertia-Version", version)
		resp, err = h.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated landing: %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	var page struct {
		Component string `json:"component"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		t.Fatal(err)
	}
	if page.Component != "Research" {
		t.Errorf("component = %q, want Research", page.Component)
	}
}

func TestResearchLauncherWithProductionDefaults(t *testing.T) {
	store, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor, err := store.LocalActor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTPInEnv(t, store, actor, "production")

	if status, body := h.request(t, http.MethodGet, "/research/launch", "", nil); status != http.StatusOK {
		t.Fatalf("launch with default APP_URL: %d %s", status, body)
	}
	h.login(t)
	if status, body := h.request(t, http.MethodGet, "/research", "", nil); status != http.StatusOK {
		t.Fatalf("authenticated landing: %d %s", status, body)
	}

	for _, host := range []string{"evil.example", "127.0.0.1:1"} {
		req, err := http.NewRequest(http.MethodGet, h.server.URL+"/research/launch", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := h.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusForbidden {
			t.Errorf("host %q: got %d, want rejection", host, resp.StatusCode)
		}
	}
}
