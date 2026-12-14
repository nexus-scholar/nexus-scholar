package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"app/bootstrap"
	"app/internal/ai"
	"app/internal/localauth"
	"app/internal/workspace"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type researchHTTP struct {
	server   *httptest.Server
	client   *http.Client
	boundary *localauth.Boundary
	app      *laravel.App
	once     sync.Once
}

func startResearchHTTP(t *testing.T, store *workspace.Store, actor string) *researchHTTP {
	t.Helper()
	return startResearchHTTPInEnv(t, store, actor, "testing")
}

func startResearchHTTPInEnv(t *testing.T, store *workspace.Store, actor, env string) *researchHTTP {
	t.Helper()
	server := httptest.NewUnstartedServer(nil)
	boundary, err := localauth.New(server.Listener.Addr().String(), actor)
	if err != nil {
		t.Fatal(err)
	}
	opts := bootstrap.ResearchOptions(boundary, store, ai.NewGateway(ai.GatewayConfig{Connections: store}))
	opts.Env = config.NewEnv(map[string]string{
		"APP_ENV": env, "DATABASE_URL": "sqlite::memory:",
		"CACHE_STORE": "memory", "QUEUE_CONNECTION": "sync",
		"OTEL_SDK_DISABLED": "true", "INERTIA_SSR": "false",
	})
	app, err := laravel.New(opts)
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	server.Config.Handler = app
	server.Start()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	h := &researchHTTP{server: server, client: &http.Client{Jar: jar}, boundary: boundary, app: app}
	t.Cleanup(h.close)
	return h
}

func (h *researchHTTP) close() {
	h.once.Do(func() { h.server.Close(); _ = h.app.Close() })
}

func (h *researchHTTP) request(t *testing.T, method, path, body string, headers map[string]string) (int, []byte) {
	t.Helper()
	response, data := h.requestFull(t, method, path, body, headers)
	return response.StatusCode, data
}

func (h *researchHTTP) requestFull(t *testing.T, method, path, body string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, h.server.URL+path, bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, data
}

func (h *researchHTTP) csrf(t *testing.T) string {
	t.Helper()
	u, err := url.Parse(h.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range h.client.Jar.Cookies(u) {
		if c.Name == "XSRF-TOKEN" {
			value, err := url.PathUnescape(c.Value)
			if err != nil {
				t.Fatal(err)
			}
			return value
		}
	}
	t.Fatal("missing XSRF-TOKEN cookie")
	return ""
}

func (h *researchHTTP) login(t *testing.T) {
	t.Helper()
	token, err := h.boundary.IssueLaunch()
	if err != nil {
		t.Fatal(err)
	}
	if status, body := h.request(t, "GET", "/research/launch", "", nil); status != 200 {
		t.Fatalf("launch page: %d %s", status, body)
	}
	headers := map[string]string{"Origin": h.server.URL, "X-Nexus-Launch": token}
	if status, body := h.request(t, "POST", "/research/launch/exchange", "", headers); status != 419 {
		t.Fatalf("exchange without CSRF: %d %s", status, body)
	}
	headers["X-XSRF-TOKEN"] = h.csrf(t)
	if status, body := h.request(t, "POST", "/research/launch/exchange", "", headers); status != 204 {
		t.Fatalf("exchange: %d %s", status, body)
	}
	headers["X-XSRF-TOKEN"] = h.csrf(t)
	if status, body := h.request(t, "POST", "/research/launch/exchange", "", headers); status != 403 {
		t.Fatalf("replayed launch secret: %d %s", status, body)
	}
}

func TestResearchWorkspaceHTTP(t *testing.T) {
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
	h := startResearchHTTP(t, store, actor)
	const path = "/api/v1/research/workspaces"
	if status, body := h.request(t, "GET", path, "", nil); status != 401 {
		t.Fatalf("unauthenticated list: %d %s", status, body)
	}
	h.login(t)
	headers := map[string]string{"Origin": h.server.URL, "Content-Type": "application/json", "Idempotency-Key": "one"}
	if status, body := h.request(t, "POST", path, `{"name":"Research"}`, headers); status != 419 {
		t.Fatalf("create without CSRF: %d %s", status, body)
	}
	headers["X-XSRF-TOKEN"] = h.csrf(t)
	status, body := h.request(t, "POST", path, `{"name":"Research"}`, headers)
	if status != 201 {
		t.Fatalf("create: %d %s", status, body)
	}
	var created workspace.Workspace
	if err := json.Unmarshal(body, &created); err != nil || created.ID == "" {
		t.Fatalf("create response: %s, %v", body, err)
	}
	if status, body = h.request(t, "GET", path+"/"+created.ID, "", nil); status != 200 {
		t.Fatalf("open: %d %s", status, body)
	}
	if status, body = h.request(t, "GET", path, "", nil); status != 200 || !bytes.Contains(body, []byte(created.ID)) {
		t.Fatalf("list: %d %s", status, body)
	}
	other := startResearchHTTP(t, store, "another-local-actor")
	other.login(t)
	if status, body = other.request(t, "GET", path+"/"+created.ID, "", nil); status != 404 {
		t.Fatalf("cross-actor open: %d %s", status, body)
	}
	other.close()
	h.close()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	reopened := startResearchHTTP(t, restarted, actor)
	reopened.login(t)
	if status, body = reopened.request(t, "GET", path+"/"+created.ID, "", nil); status != 200 || !bytes.Contains(body, []byte(created.ID)) {
		t.Fatalf("reopen after restart: %d %s", status, body)
	}
}
