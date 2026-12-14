package researchworkspaces_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"

	"app/bootstrap"
	"app/internal/ai"
	"app/internal/localauth"
	"app/internal/workspace"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

func TestAuditHTTP(t *testing.T) {
	root := t.TempDir()
	store, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	actor, err := store.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(ctx, actor, "create", "Test")
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.Create(ctx, "another-actor", "other", "Private workspace")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(nil)
	boundary, err := localauth.New(server.Listener.Addr().String(), actor)
	if err != nil {
		t.Fatal(err)
	}
	opts := bootstrap.ResearchOptions(boundary, store, ai.NewGateway(ai.GatewayConfig{Connections: store}))
	opts.Env = config.NewEnv(map[string]string{
		"APP_ENV": "testing", "DATABASE_URL": "sqlite::memory:", "CACHE_STORE": "memory",
		"QUEUE_CONNECTION": "sync", "OTEL_SDK_DISABLED": "true", "INERTIA_SSR": "false",
	})
	app, err := laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	server.Config.Handler = app
	server.Start()
	defer server.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	request := func(method, path string, headers map[string]string) (int, http.Header, []byte) {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, res.Header, body
	}
	path := "/api/v1/research/workspaces/" + created.ID + "/audit"
	if status, _, _ := request("POST", path+"/exports", nil); status != 401 && status != 419 {
		t.Fatalf("guest export: %d", status)
	}
	if status, _, _ := request("GET", path, nil); status != 401 {
		t.Fatalf("guest history: %d", status)
	}
	token, err := boundary.IssueLaunch()
	if err != nil {
		t.Fatal(err)
	}
	request("GET", "/research/launch", nil)
	u, _ := url.Parse(server.URL)
	csrf := func() string {
		for _, c := range jar.Cookies(u) {
			if c.Name == "XSRF-TOKEN" {
				value, _ := url.PathUnescape(c.Value)
				return value
			}
		}
		t.Fatal("missing CSRF token")
		return ""
	}
	headers := map[string]string{"Origin": server.URL, "X-Nexus-Launch": token, "X-XSRF-TOKEN": csrf()}
	if status, _, body := request("POST", "/research/launch/exchange", headers); status != 204 {
		t.Fatalf("login: %d %s", status, body)
	}
	headers = map[string]string{"Origin": server.URL, "X-XSRF-TOKEN": csrf()}
	if status, _, _ := request("GET", path+"?limit=101", nil); status != 422 {
		t.Fatalf("invalid limit: %d", status)
	}
	if status, _, _ := request("GET", "/api/v1/research/workspaces/WSP-00000000000000000000000000000000/audit", nil); status != 404 {
		t.Fatalf("missing workspace: %d", status)
	}
	status, responseHeaders, body := request("GET", path, nil)
	var history struct {
		Events []struct {
			Envelope map[string]any `json:"envelope"`
		} `json:"events"`
	}
	if status != 200 || responseHeaders.Get("Cache-Control") != "no-store" || json.Unmarshal(body, &history) != nil || len(history.Events) != 1 || history.Events[0].Envelope["workspace_id"] != created.ID {
		t.Fatalf("history: %d %s", status, body)
	}
	check := func(want string) {
		t.Helper()
		status, responseHeaders, body := request("POST", path+"/verifications", headers)
		var result map[string]any
		if status != 200 || responseHeaders.Get("Cache-Control") != "no-store" || json.Unmarshal(body, &result) != nil || result["status"] != want || result["checkpoint_status"] != "not_available" || result["checkpoint_limitation"] == "" {
			t.Fatalf("verification: %d %s", status, body)
		}
		if want == "failed" && result["failure"] == nil {
			t.Fatalf("missing failure: %s", body)
		}
	}
	check("verified")
	status, responseHeaders, body = request("POST", path+"/exports", headers)
	var bundle workspace.AuditExport
	if status != 200 || responseHeaders.Get("Cache-Control") != "no-store" || json.Unmarshal(body, &bundle) != nil || bundle.Manifest.Label != "Event chain checked" || len(bundle.Events) != 1 {
		t.Fatalf("export: %d %s", status, body)
	}
	if status, _, body = request("POST", "/api/v1/research/workspaces/WSP-00000000000000000000000000000000/audit/exports", headers); status != 404 {
		t.Fatalf("missing export: %d %s", status, body)
	}
	if status, _, body = request("POST", "/api/v1/research/workspaces/"+other.ID+"/audit/exports", headers); status != 404 || bytes.Contains(body, []byte("Private workspace")) || bytes.Contains(body, []byte(`"events"`)) || bytes.Contains(body, []byte(other.ID)) {
		t.Fatalf("cross-owner export: %d %s", status, body)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, created.ID, "workspace.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE audit_events SET event_hash='tampered' WHERE sequence=1`); err != nil {
		t.Fatal(err)
	}
	check("failed")
	if status, _, body = request("POST", path+"/exports", headers); status != 409 {
		t.Fatalf("corrupt export: %d %s", status, body)
	}
	if status, _, body = request("GET", path, nil); status != 200 {
		t.Fatalf("history after corruption: %d %s", status, body)
	}
	if _, err = db.Exec(`UPDATE audit_events SET envelope=zeroblob(?) WHERE sequence=1`, workspace.MaxAuditExportBytes+1); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if status, _, body = request("POST", path+"/exports", headers); status != 413 {
		t.Fatalf("oversized export: %d %s", status, body)
	}
}
