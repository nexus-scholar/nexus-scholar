package nexus

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"
)

const nativeBundleLimit = 8 << 20

var nativeArtifactPath = regexp.MustCompile(`^artifacts/corpus_snapshot/ART-corpus-[a-f0-9]{32}\.json$`)
var nativeWorkspaceID = regexp.MustCompile(`^WSP-[a-f0-9]{32}$`)
var nativePath = regexp.MustCompile(`^[a-zA-Z0-9_./-]+$`)

type nativeFile struct {
	Path string `json:"path"`
	Size int    `json:"size"`
	SHA  string `json:"sha256"`
}
type nativeManifest struct {
	Version        string       `json:"version"`
	Authentication string       `json:"authentication"`
	HarnessCommit  string       `json:"harness_commit"`
	HarnessVersion string       `json:"harness_version"`
	WorkspaceID    string       `json:"workspace_id"`
	ArtifactID     string       `json:"artifact_id"`
	Files          []nativeFile `json:"files"`
}
type nativeEnvelope struct {
	Manifest    string            `json:"manifest"`
	ManifestSHA string            `json:"manifest_sha256"`
	Files       map[string]string `json:"files"`
}

func decodeJSON(raw []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	return nil
}

func validateNativeBundle(raw []byte) (nativeManifest, []nativeFile, error) {
	var zero nativeManifest
	if len(raw) == 0 || len(raw) > nativeBundleLimit {
		return zero, nil, invalid("Choose a native Nexus project bundle up to 8 MiB.")
	}
	var env nativeEnvelope
	if err := decodeJSON(raw, &env); err != nil {
		return zero, nil, invalid("Bundle JSON is malformed or contains unknown fields.")
	}
	manifestRaw, err := base64.StdEncoding.Strict().DecodeString(env.Manifest)
	if err != nil || len(manifestRaw) > nativeBundleLimit {
		return zero, nil, invalid("Bundle manifest encoding is invalid.")
	}
	if digest(manifestRaw) != env.ManifestSHA {
		return zero, nil, invalid("Bundle manifest SHA-256 does not match.")
	}
	var m nativeManifest
	if err := decodeJSON(manifestRaw, &m); err != nil {
		return zero, nil, invalid("Bundle manifest is malformed.")
	}
	if m.Version != "nexus.scholar.open-project.v1" || m.Authentication != "unsigned" || m.HarnessCommit != "a0191cc6b9d2eb39f2739aad7b4b808b745dc45d" || m.HarnessVersion != "1.1.0b6" || !nativeWorkspaceID.MatchString(m.WorkspaceID) || m.ArtifactID == "" || len(m.Files) < 7 || len(m.Files) > 32 {
		return zero, nil, invalid("Unsupported or incomplete native project export profile.")
	}
	if len(env.Files) != len(m.Files) {
		return zero, nil, invalid("Bundle file list does not match its manifest.")
	}
	listed := make(map[string]nativeFile, len(m.Files))
	total := 0
	for _, f := range m.Files {
		if f.Path == "" || !nativePath.MatchString(f.Path) || strings.Contains(f.Path, "..") || f.Size <= 0 || f.Size > 2<<20 || !strings.HasPrefix(f.SHA, "sha256:") || len(f.SHA) != 71 {
			return zero, nil, invalid("Manifest contains an invalid file entry.")
		}
		if _, exists := listed[f.Path]; exists {
			return zero, nil, invalid("Manifest has duplicate file paths.")
		}
		listed[f.Path] = f
		encoded, ok := env.Files[f.Path]
		if !ok {
			return zero, nil, invalid("A manifest file is missing.")
		}
		b, e := base64.StdEncoding.Strict().DecodeString(encoded)
		if e != nil || len(b) != f.Size || digest(b) != f.SHA {
			return zero, nil, invalid("A project file failed its size or SHA-256 check.")
		}
		total += len(b)
		if total > nativeBundleLimit {
			return zero, nil, invalid("Project payload exceeds 8 MiB.")
		}
	}
	for path := range env.Files {
		if _, ok := listed[path]; !ok {
			return zero, nil, invalid("Bundle contains an unlisted file.")
		}
	}
	if _, ok := listed["project.json"]; !ok {
		return zero, nil, invalid("Bundle is missing project identity.")
	}
	if _, ok := listed["protocol.json"]; !ok {
		return zero, nil, invalid("Bundle is missing its protocol.")
	}
	if _, ok := listed["protocol.canonical.json"]; !ok {
		return zero, nil, invalid("Bundle is missing its canonical protocol.")
	}
	if _, ok := listed["audit/artifact_registry.json"]; !ok {
		return zero, nil, invalid("Bundle is missing artifact registry lineage.")
	}
	if _, ok := listed["literature/verified.json"]; !ok {
		return zero, nil, invalid("Bundle is missing verified records.")
	}
	if _, ok := listed["literature/raw/ris/sources.json"]; !ok {
		return zero, nil, invalid("Bundle is missing source lineage.")
	}
	artifactPath := "artifacts/corpus_snapshot/" + m.ArtifactID + ".json"
	if !nativeArtifactPath.MatchString(artifactPath) {
		return zero, nil, invalid("Native corpus artifact ID is invalid.")
	}
	if _, ok := listed[artifactPath]; !ok {
		return zero, nil, invalid("Bundle is missing the registered corpus artifact.")
	}
	manifestFiles := append([]nativeFile(nil), m.Files...)
	sort.Slice(manifestFiles, func(i, j int) bool { return manifestFiles[i].Path < manifestFiles[j].Path })
	for i := range manifestFiles {
		if manifestFiles[i] != m.Files[i] {
			return zero, nil, invalid("Manifest entries must be uniquely sorted by path.")
		}
	}
	files := make([]nativeFile, 0, len(m.Files))
	for _, f := range m.Files {
		files = append(files, f)
	}
	return m, files, nil
}

func bundleFile(env nativeEnvelope, path string) ([]byte, error) {
	encoded, ok := env.Files[path]
	if !ok {
		return nil, invalid("A required lineage file is missing.")
	}
	return base64.StdEncoding.Strict().DecodeString(encoded)
}

func verifyNativeLineage(raw []byte, m nativeManifest) error {
	var env nativeEnvelope
	if err := decodeJSON(raw, &env); err != nil {
		return err
	}
	projectRaw, _ := bundleFile(env, "project.json")
	var project struct {
		WorkspaceID string `json:"registered_workspace_id"`
	}
	if json.Unmarshal(projectRaw, &project) != nil || project.WorkspaceID != m.WorkspaceID {
		return invalid("Project and manifest workspace identities disagree.")
	}
	canonical, _ := bundleFile(env, "protocol.canonical.json")
	protocolRaw, _ := bundleFile(env, "protocol.json")
	if len(canonical) == 0 || len(protocolRaw) == 0 {
		return invalid("Protocol lineage is empty.")
	}
	protocolValue, err := decodeJSONNumbers(canonical)
	if err != nil {
		return invalid("Canonical protocol JSON is malformed.")
	}
	rawProtocolValue, err := decodeJSONNumbers(protocolRaw)
	if err != nil || !reflect.DeepEqual(rawProtocolValue, protocolValue) {
		return invalid("Raw and canonical protocol files disagree.")
	}
	artifactPath := "artifacts/corpus_snapshot/" + m.ArtifactID + ".json"
	artifactRaw, _ := bundleFile(env, artifactPath)
	var artifact struct {
		ArtifactID          string `json:"artifact_id"`
		WorkspaceID         string `json:"workspace_id"`
		ProtocolFingerprint string `json:"protocol_fingerprint"`
		Inputs              []any  `json:"inputs"`
	}
	if json.Unmarshal(artifactRaw, &artifact) != nil || artifact.ArtifactID != m.ArtifactID || artifact.WorkspaceID != m.WorkspaceID || artifact.ProtocolFingerprint != digest(canonical) || len(artifact.Inputs) != 0 {
		return invalid("Corpus artifact identity or protocol lineage does not match.")
	}
	var registry struct {
		Artifacts map[string]struct {
			Path string `json:"path"`
			SHA  string `json:"sha256"`
			Type string `json:"artifact_type"`
		} `json:"artifacts"`
	}
	registryRaw, _ := bundleFile(env, "audit/artifact_registry.json")
	if json.Unmarshal(registryRaw, &registry) != nil {
		return invalid("Artifact registry is malformed.")
	}
	entry, ok := registry.Artifacts[m.ArtifactID]
	artifactValue, err := decodeJSONNumbers(artifactRaw)
	if err != nil {
		return invalid("Corpus artifact JSON is malformed.")
	}
	canonicalArtifact, err := canonicalJSON(artifactValue)
	if err != nil || !ok || entry.Path != artifactPath || entry.Type != "corpus_snapshot" || entry.SHA != digest(canonicalArtifact) {
		return invalid("Corpus artifact is not bound by the registry.")
	}
	recordsRaw, _ := bundleFile(env, "literature/verified.json")
	var rows []json.RawMessage
	if json.Unmarshal(recordsRaw, &rows) != nil || len(rows) == 0 || len(rows) > 5000 {
		return invalid("Verified record lineage is missing.")
	}
	var sources struct {
		Schema  string `json:"schema"`
		Sources []struct {
			StoredAs string `json:"stored_as"`
			SHA      string `json:"sha256"`
		} `json:"sources"`
	}
	sourcesRaw, _ := bundleFile(env, "literature/raw/ris/sources.json")
	if json.Unmarshal(sourcesRaw, &sources) != nil || sources.Schema != "nexus.corpus-sources.v1" || len(sources.Sources) == 0 || len(sources.Sources) > 24 || len(rows) > 5000 {
		return invalid("Captured source lineage is malformed or outside the supported bounds.")
	}
	for _, source := range sources.Sources {
		if source.StoredAs == "" || strings.Contains(source.StoredAs, "..") {
			return invalid("A native source path is invalid.")
		}
		b, e := bundleFile(env, source.StoredAs)
		if e != nil || digest(b) != "sha256:"+source.SHA {
			return invalid("A captured source file failed its native SHA-256 binding.")
		}
	}
	return nil
}

func canonicalJSON(value any) ([]byte, error) {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if err := e.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

func decodeJSONNumbers(raw []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value any
	if err := d.Decode(&value); err != nil {
		return nil, err
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("trailing JSON data")
	}
	return value, nil
}

func readNativeUpload(r *web.Request) ([]byte, error) {
	form, err := r.Bind[struct {
		Bundle *web.Upload `json:"bundle"`
	}]()
	if err != nil || form.Bundle == nil || form.Bundle.Size > nativeBundleLimit {
		return nil, invalid("Choose one native Nexus bundle up to 8 MiB.")
	}
	h, err := form.Bundle.Open()
	if err != nil {
		return nil, err
	}
	defer h.Close()
	return io.ReadAll(io.LimitReader(h, nativeBundleLimit+1))
}

func importProjectBundle(r *web.Request) *web.Response {
	raw, err := readNativeUpload(r)
	if err != nil {
		return importError(r, err)
	}
	m, entries, err := validateNativeBundle(raw)
	if err != nil {
		return importError(r, err)
	}
	if err = verifyNativeLineage(raw, m); err != nil {
		return importError(r, err)
	}
	ws, err := currentWorkspace(r)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}
	var env nativeEnvelope
	_ = decodeJSON(raw, &env)
	var idBytes [16]byte
	if _, err = rand.Read(idBytes[:]); err != nil {
		return web.Fail(err)
	}
	manifestSHA := env.ManifestSHA
	bundleSHA := digest(raw)
	id := "IMP-" + fmt.Sprintf("%x", idBytes[:])
	err = db.Transaction(r, func(ctx context.Context) error {
		_, e := db.Exec(ctx, "INSERT INTO native_imports(id,workspace_id,manifest_sha,bundle_sha,bundle,imported_at) VALUES(?,?,?,?,?,?) ON CONFLICT(workspace_id,manifest_sha) DO NOTHING", id, ws.ID, manifestSHA, bundleSHA, raw, time.Now().UTC().Format(time.RFC3339))
		if e != nil {
			return e
		}
		stored, e := db.SelectOne[struct{ ID string }](ctx, "SELECT id FROM native_imports WHERE workspace_id=? AND manifest_sha=?", ws.ID, manifestSHA)
		if e != nil {
			return e
		}
		id = stored.ID
		for _, entry := range entries {
			b, e := base64.StdEncoding.Strict().DecodeString(env.Files[entry.Path])
			if e != nil {
				return e
			}
			_, e = db.Exec(ctx, "INSERT INTO native_import_files(import_id,path,sha256,raw) VALUES(?,?,?,?) ON CONFLICT(import_id,path) DO NOTHING", id, entry.Path, entry.SHA, b)
			if e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return importError(r, err)
	}
	return web.Redirect("/projects/imports/" + id).WithStatus(http.StatusSeeOther)
}

func projectImports(r *web.Request) *web.Response {
	ws, err := currentWorkspace(r)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}
	items, err := db.Select[NativeImport](r, "SELECT id,manifest_sha,bundle_sha,imported_at FROM native_imports WHERE workspace_id=? ORDER BY rowid DESC", ws.ID)
	if err != nil {
		return web.Fail(err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<main><h1>Read-only native project snapshots</h1><p>Unsigned bundles are integrity-checked and kept inside this workspace. This demo does not write back to the Python project.</p><a href=\"/\">RIS audit</a><form method=\"post\" enctype=\"multipart/form-data\"><input type=\"hidden\" name=\"_token\" value=\"%s\"><input name=\"bundle\" type=\"file\" accept=\".json\" required><button>Verify and import</button></form>", r.Session().Token())
	for _, x := range items {
		fmt.Fprintf(&b, "<p><a href=\"/projects/imports/%s\">%s · %s</a></p>", x.ID, x.ImportedAt, x.ManifestSHA)
	}
	b.WriteString("</main>")
	return web.HTML(b.String()).WithHeader("Cache-Control", "no-store")
}
func showProjectImport(r *web.Request) *web.Response {
	ws, err := currentWorkspace(r)
	if err != nil {
		return web.Abort(http.StatusForbidden)
	}
	id := r.PathValue("id")
	item, err := db.SelectOne[NativeImport](r, "SELECT id,manifest_sha,bundle_sha,imported_at FROM native_imports WHERE workspace_id=? AND id=?", ws.ID, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	files, err := db.Select[struct {
		Path string
		SHA  string `db:"sha256"`
		Raw  []byte
	}](r, "SELECT path,sha256,raw FROM native_import_files WHERE import_id=? ORDER BY path", id)
	if err != nil {
		return web.Fail(err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<main><a href=\"/projects/imports\">Back</a><h1>Integrity-checked unsigned project snapshot</h1><p>Import: %s</p><p>Manifest SHA-256: %s</p><p>Bundle SHA-256: %s</p><p>Imported: %s</p><h2>Preserved files and lineage</h2><ul>", item.ID, item.ManifestSHA, item.BundleSHA, item.ImportedAt)
	for _, f := range files {
		fmt.Fprintf(&b, "<li><code>%s</code> · %d bytes · <code>%s</code></li>", f.Path, len(f.Raw), f.SHA)
	}
	b.WriteString("</ul></main>")
	return web.HTML(b.String()).WithHeader("Cache-Control", "no-store")
}
