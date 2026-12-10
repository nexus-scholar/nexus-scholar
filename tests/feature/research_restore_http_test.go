package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"app/internal/workspace"
)

func (h *researchHTTP) requestRaw(t *testing.T, method, requestPath string, body io.Reader, contentType string, headers map[string]string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, h.server.URL+requestPath, body)
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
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
	return resp.StatusCode, resp.Header, data
}

func TestResearchBackupAndRestoreHTTPJourney(t *testing.T) {
	ctx := context.Background()
	source, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	sourceActor, err := source.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	created, err := source.Create(ctx, sourceActor, "workspace", "Portable")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = source.CreateDraft(ctx, sourceActor, created.ID, "draft", "PRISMA_SLR", "1", json.RawMessage(`{"intent":{},"field_origins":{}}`)); err != nil {
		t.Fatal(err)
	}
	writer := startResearchHTTP(t, source, sourceActor)
	writer.login(t)
	backupPath := "/api/v1/research/workspaces/" + created.ID + "/backups"
	if status, _, _ := writer.requestRaw(t, "POST", backupPath, nil, "", map[string]string{"Origin": writer.server.URL}); status != 419 {
		t.Fatalf("backup without CSRF: %d", status)
	}
	status, headers, backup := writer.requestRaw(t, "POST", backupPath, nil, "", map[string]string{"Origin": writer.server.URL, "X-XSRF-TOKEN": writer.csrf(t)})
	if status != 200 || len(backup) == 0 || !strings.Contains(headers.Get("Content-Type"), "zip") {
		t.Fatalf("backup: %d %s %d bytes", status, headers.Get("Content-Type"), len(backup))
	}
	if disposition := headers.Get("Content-Disposition"); !strings.Contains(disposition, created.ID) {
		t.Fatalf("backup filename: %q", disposition)
	}
	writer.close()

	receiver, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiverActor, err := receiver.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reader := startResearchHTTP(t, receiver, receiverActor)
	defer reader.close()
	const restores = "/api/v1/research/workspace-restores"
	if status, _, _ := reader.requestRaw(t, "GET", restores+"/OP-00000000000000000000000000000000", nil, "", nil); status != 401 {
		t.Fatalf("unauthenticated restore status: %d", status)
	}
	reader.login(t)
	if items, err := receiver.List(ctx, receiverActor); err != nil || len(items) != 0 {
		t.Fatalf("receiver catalog not empty: %+v %v", items, err)
	}
	var form bytes.Buffer
	multipartWriter := multipart.NewWriter(&form)
	part, err := multipartWriter.CreateFormFile("package", "portable.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(backup); err != nil {
		t.Fatal(err)
	}
	if err = multipartWriter.Close(); err != nil {
		t.Fatal(err)
	}
	contentType := multipartWriter.FormDataContentType()
	if status, _, _ := reader.requestRaw(t, "POST", restores, bytes.NewReader(form.Bytes()), contentType, map[string]string{"Origin": reader.server.URL}); status != 419 {
		t.Fatalf("restore without CSRF: %d", status)
	}
	status, _, body := reader.requestRaw(t, "POST", restores, bytes.NewReader(form.Bytes()), contentType, map[string]string{"Origin": reader.server.URL, "X-XSRF-TOKEN": reader.csrf(t)})
	if status != 201 {
		t.Fatalf("stage restore: %d %s", status, body)
	}
	var inspection workspace.RestoreInspection
	if err = json.Unmarshal(body, &inspection); err != nil || inspection.WorkspaceID != created.ID || inspection.ManifestDigest == "" {
		t.Fatalf("inspection: %s %v", body, err)
	}
	confirmPath := restores + "/" + inspection.RestoreID + "/confirmations"
	confirmBody, _ := json.Marshal(map[string]string{"manifest_digest": inspection.ManifestDigest, "acknowledgment": workspace.RestoreConfirmation})
	status, _, body = reader.requestRaw(t, "POST", confirmPath, bytes.NewReader(confirmBody), "application/json", map[string]string{"Origin": reader.server.URL, "X-XSRF-TOKEN": reader.csrf(t)})
	if status != 201 {
		t.Fatalf("confirm restore: %d %s", status, body)
	}
	var confirmed workspace.RestoreStatus
	if err = json.Unmarshal(body, &confirmed); err != nil || confirmed.State != "published" || confirmed.GrantedTo != receiverActor {
		t.Fatalf("confirmation: %s %v", body, err)
	}
	if status, _, body = reader.requestRaw(t, "GET", restores+"/"+inspection.RestoreID, nil, "", nil); status != 200 {
		t.Fatalf("restore status: %d %s", status, body)
	}
	if status, _, body = reader.requestRaw(t, "GET", "/api/v1/research/workspaces/"+created.ID, nil, "", nil); status != 200 {
		t.Fatalf("open restored: %d %s", status, body)
	}
	secondStatus, _, _ := reader.requestRaw(t, "POST", restores, bytes.NewReader(form.Bytes()), contentType, map[string]string{"Origin": reader.server.URL, "X-XSRF-TOKEN": reader.csrf(t)})
	if secondStatus != http.StatusConflict {
		t.Fatalf("second restore: %d", secondStatus)
	}
	foreign := startResearchHTTP(t, receiver, "ACT-00000000000000000000000000000000")
	foreign.login(t)
	if status, _, _ = foreign.requestRaw(t, "GET", restores+"/"+inspection.RestoreID, nil, "", nil); status != 404 {
		t.Fatalf("foreign status: %d", status)
	}
}
