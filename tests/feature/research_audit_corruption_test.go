package feature_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"path/filepath"
	"testing"

	"app/internal/workspace"
)

func TestResearchAuditHistoryPreservesMalformedCreationEvent(t *testing.T) {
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
	w, err := store.Create(ctx, actor, "workspace", "Synthetic")
	if err != nil {
		t.Fatal(err)
	}
	h := startResearchHTTP(t, store, actor)
	h.login(t)
	path := filepath.ToSlash(filepath.Join(root, w.ID, "workspace.sqlite"))
	if path[0] != '/' {
		path = "/" + path
	}
	dbURL := url.URL{Scheme: "file", Path: path}
	db, err := sql.Open("sqlite", dbURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE audit_events SET envelope='not json' WHERE sequence=1`); err != nil {
		t.Fatal(err)
	}
	audit := "/api/v1/research/workspaces/" + w.ID + "/audit"
	status, body := h.request(t, "GET", audit, "", nil)
	var history struct {
		Events []struct {
			Base64   string `json:"envelope_base64"`
			Envelope any    `json:"envelope"`
		} `json:"events"`
	}
	if err := json.Unmarshal(body, &history); status != 200 || err != nil || len(history.Events) != 1 || history.Events[0].Base64 != "bm90IGpzb24=" || history.Events[0].Envelope != nil {
		t.Fatalf("history: status=%d body=%s error=%v", status, body, err)
	}
	headers := map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t)}
	status, body = h.request(t, "POST", audit+"/verifications", "", headers)
	var verification struct {
		Status  string `json:"status"`
		Failure struct {
			Code     string `json:"code"`
			Sequence int    `json:"sequence"`
		} `json:"failure"`
	}
	if err := json.Unmarshal(body, &verification); status != 200 || err != nil || verification.Status != "failed" || verification.Failure.Code == "" || verification.Failure.Sequence != 1 {
		t.Fatalf("verification: status=%d body=%s error=%v", status, body, err)
	}
}
