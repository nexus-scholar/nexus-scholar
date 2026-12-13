package feature_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"app/internal/workspace"

	_ "modernc.org/sqlite"
)

func confirmedReviewForCorpus(t *testing.T, store *workspace.Store, actor, workspaceID, webIDPrefix string) (reviewID, fingerprint, draftID string) {
	t.Helper()
	ctx := context.Background()
	raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "inception", "testdata", "native-unrestricted.intent.json"))
	if err != nil {
		t.Fatal(err)
	}
	var intent map[string]json.RawMessage
	if err := json.Unmarshal(raw, &intent); err != nil {
		t.Fatal(err)
	}
	delete(intent, "protocol_id")
	delete(intent, "genesis_timestamp")
	snapshot := map[string]any{"intent": intent, "field_origins": map[string]string{"language_scope": "researcher"}}
	draft, err := store.CreateDraft(ctx, actor, workspaceID, webIDPrefix+"-draft", "PRISMA_SLR", "1", mustJSON(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	preview, err := store.CreatePreview(ctx, actor, workspaceID, draft.ID, draft.Revision)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := store.ConfirmDraft(ctx, actor, workspaceID, draft.ID, webIDPrefix+"-confirm", preview.ID, preview.Fingerprint, preview.RequiredAcknowledgments)
	if err != nil {
		t.Fatal(err)
	}
	return receipt.ReviewID, receipt.Fingerprint, draft.ID
}

func mustJSON(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return raw
}

func (h *researchHTTP) stageCorpus(t *testing.T, path, key, label, fileName string, content []byte) (int, []byte) {
	t.Helper()
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("label", label); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t), "Idempotency-Key": key}
	status, _, body := h.requestRaw(t, "POST", path, bytes.NewReader(form.Bytes()), writer.FormDataContentType(), headers)
	return status, body
}

func loadPhase3Fixture(t *testing.T) phase3Fixture {
	t.Helper()
	raw, err := os.ReadFile("../fixtures/screening/phase3-acceptance.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture phase3Fixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func TestResearchCorpusHTTPJourney(t *testing.T) {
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
	ws, err := store.Create(ctx, actor, "corpus-ws", "Corpus")
	if err != nil {
		t.Fatal(err)
	}
	reviewID, protocolFingerprint, _ := confirmedReviewForCorpus(t, store, actor, ws.ID, "main")
	// An unconfirmed draft in the same workspace.
	unconfirmedDraft, err := store.CreateDraft(ctx, actor, ws.ID, "unconfirmed-draft", "PRISMA_SLR", "1", json.RawMessage(`{"intent":{},"field_origins":{}}`))
	if err != nil {
		t.Fatal(err)
	}

	fixture := loadPhase3Fixture(t)
	sourcesByKey := map[string]struct {
		Label, FileName, Content string
	}{}
	for _, source := range fixture.Sources {
		fileName := source.Key + ".ris"
		if source.Format == "nbib" {
			fileName = source.Key + "-set.nbib"
		}
		sourcesByKey[source.Key] = struct {
			Label, FileName, Content string
		}{source.Label, fileName, source.Content}
	}

	h := startResearchHTTP(t, store, actor)
	h.login(t)
	corpusBase := "/api/v1/research/workspaces/" + ws.ID + "/reviews/" + reviewID + "/corpus"

	// Accept/preview before a protocol is confirmed is refused.
	unconfirmedPath := "/api/v1/research/workspaces/" + ws.ID + "/reviews/" + unconfirmedDraft.ID + "/corpus/preview"
	if status, body := h.request(t, "GET", unconfirmedPath, "", headersFor(h, t)); status != http.StatusConflict || !strings.Contains(string(body), "REVIEW_NOT_CONFIRMED") {
		t.Fatalf("preview before confirmation: %d %s", status, body)
	}

	// Stage the PubMed NBIB source.
	pubmed := sourcesByKey["pubmed"]
	status, body := h.stageCorpus(t, corpusBase+"/sources", "stage-pubmed", pubmed.Label, pubmed.FileName, []byte(pubmed.Content))
	if status != http.StatusCreated {
		t.Fatalf("stage pubmed: %d %s", status, body)
	}
	var pubmedSource workspace.CorpusSource
	if err := json.Unmarshal(body, &pubmedSource); err != nil {
		t.Fatal(err)
	}
	if pubmedSource.RecordCount != 3 || len(pubmedSource.Records) != 3 || len(pubmedSource.Diagnostics) != 0 {
		t.Fatalf("pubmed source: %+v", pubmedSource)
	}
	first := pubmedSource.Records[0]
	if first.PubmedID == nil || *first.PubmedID != "40000001" || first.Year == nil || *first.Year != 2024 ||
		first.Title == nil || *first.Title != "Deep learning weed detection from UAV imagery in maize: a comparison of convolutional architectures." ||
		first.Abstract == nil || *first.Abstract != "PubMed abstract one." {
		t.Fatalf("pubmed-1 record: %+v", first)
	}

	// Stage the IEEE RIS source (bad-tag line 1, bad-year line 22).
	ieee := sourcesByKey["ieee"]
	status, body = h.stageCorpus(t, corpusBase+"/sources", "stage-ieee", ieee.Label, ieee.FileName, []byte(ieee.Content))
	if status != http.StatusCreated {
		t.Fatalf("stage ieee: %d %s", status, body)
	}
	var ieeeSource workspace.CorpusSource
	if err := json.Unmarshal(body, &ieeeSource); err != nil {
		t.Fatal(err)
	}
	if ieeeSource.RecordCount != 4 || len(ieeeSource.Records) != 4 {
		t.Fatalf("ieee source records: %+v", ieeeSource)
	}
	if len(ieeeSource.Diagnostics) != 2 ||
		ieeeSource.Diagnostics[0].Line != 1 || ieeeSource.Diagnostics[0].Code != "IMPORT_BAD_TAG" ||
		ieeeSource.Diagnostics[1].Line != 22 || ieeeSource.Diagnostics[1].Code != "IMPORT_BAD_YEAR" {
		t.Fatalf("ieee diagnostics: %+v", ieeeSource.Diagnostics)
	}
	ieeeFirst := ieeeSource.Records[0]
	if ieeeFirst.DOIOriginal == nil || *ieeeFirst.DOIOriginal != "10.1000/M5C-1" ||
		ieeeFirst.DOINormalized == nil || *ieeeFirst.DOINormalized != "10.1000/m5c-1" {
		t.Fatalf("ieee-1 doi: %+v", ieeeFirst)
	}
	if ieeeSource.Records[3].Year != nil {
		t.Fatalf("ieee-4 year must be null: %+v", ieeeSource.Records[3])
	}
	// Expected record fields (fixture expected_records).
	expectRecord := func(source *workspace.CorpusSource, position int, want struct {
		Title string
		Year  *int
		DOI   *string
	}) {
		record := source.Records[position-1]
		if record.Title == nil || *record.Title != want.Title {
			t.Fatalf("record %s position %d title: %+v want %q", source.Label, position, record.Title, want.Title)
		}
		if (record.Year == nil) != (want.Year == nil) || (record.Year != nil && *record.Year != *want.Year) {
			t.Fatalf("record position %d year: %v want %v", position, record.Year, want.Year)
		}
	}
	intPtr := func(v int) *int { return &v }
	expectRecord(&pubmedSource, 2, struct {
		Title string
		Year  *int
		DOI   *string
	}{"Hyperspectral weed discrimination.", intPtr(2021), nil})
	expectRecord(&ieeeSource, 2, struct {
		Title string
		Year  *int
		DOI   *string
	}{"Hyperspectral weed discrimination", intPtr(2022), nil})
	expectRecord(&ieeeSource, 4, struct {
		Title string
		Year  *int
		DOI   *string
	}{"Field notes on grass weed pressure", nil, nil})

	// Idempotent staging replay returns the same source.
	status, body = h.stageCorpus(t, corpusBase+"/sources", "stage-ieee", ieee.Label, ieee.FileName, []byte(ieee.Content))
	if status != http.StatusCreated {
		t.Fatalf("stage ieee replay: %d %s", status, body)
	}
	var replay workspace.CorpusSource
	if err := json.Unmarshal(body, &replay); err != nil || replay.ID != ieeeSource.ID {
		t.Fatalf("stage replay: %+v %v", replay, err)
	}

	// List sources.
	status, body = h.request(t, "GET", corpusBase+"/sources", "", headersFor(h, t))
	if status != 200 {
		t.Fatalf("list sources: %d %s", status, body)
	}
	var listed struct {
		Items []workspace.CorpusSource `json:"items"`
	}
	if err := json.Unmarshal(body, &listed); err != nil || len(listed.Items) != 2 {
		t.Fatalf("listed sources: %s %v", body, err)
	}

	// Preview: 7 records -> 5 studies with the fixture clusters.
	status, body = h.request(t, "GET", corpusBase+"/preview", "", headersFor(h, t))
	if status != 200 {
		t.Fatalf("preview: %d %s", status, body)
	}
	var preview workspace.CorpusPreview
	if err := json.Unmarshal(body, &preview); err != nil {
		t.Fatal(err)
	}
	if preview.RecordCount != 7 || preview.StudyCount != 5 || len(preview.Studies) != 5 {
		t.Fatalf("preview counts: %+v", preview)
	}
	recordKeyOf := func(record workspace.CorpusRecord) string {
		switch record.SourceID {
		case pubmedSource.ID:
			return fmt.Sprintf("pubmed-%d", record.Position)
		case ieeeSource.ID:
			return fmt.Sprintf("ieee-%d", record.Position)
		default:
			return "unknown-" + record.ID
		}
	}
	gotClusters := map[string][]string{}
	for _, study := range preview.Studies {
		keys := []string{}
		for _, record := range study.Records {
			keys = append(keys, recordKeyOf(record))
		}
		sort.Strings(keys)
		gotClusters[strings.Join(keys, ",")] = keys
		// Representative is the first member in staging order.
		if len(study.Records) > 0 && study.RepresentativeRecordID != study.Records[0].ID {
			t.Fatalf("representative is not first member: %+v", study)
		}
	}
	wantClusters := map[string]bool{
		"ieee-1,pubmed-1": true,
		"ieee-2,pubmed-2": true,
		"pubmed-3":        true,
		"ieee-3":          true,
		"ieee-4":          true,
	}
	for joined := range gotClusters {
		if !wantClusters[joined] {
			t.Fatalf("unexpected cluster %q in %v", joined, gotClusters)
		}
	}
	if len(gotClusters) != len(wantClusters) {
		t.Fatalf("clusters: %v", gotClusters)
	}
	for _, study := range preview.Studies {
		keys := []string{}
		for _, record := range study.Records {
			keys = append(keys, recordKeyOf(record))
		}
		sort.Strings(keys)
		joined := strings.Join(keys, ",")
		if joined == "ieee-1,pubmed-1" {
			if study.Rule != "doi" || study.DisplayAbstract == nil || *study.DisplayAbstract != "PubMed abstract one." {
				t.Fatalf("doi cluster: %+v", study)
			}
		}
		if joined == "ieee-2,pubmed-2" {
			if study.Rule != "fuzzy_title_author_year" || study.DisplayAbstract == nil || *study.DisplayAbstract != "PubMed abstract two." {
				t.Fatalf("fuzzy cluster: %+v", study)
			}
		}
	}
	if len(preview.Studies) >= 1 {
		// No snapshot persisted by preview.
		if status, body := h.request(t, "GET", corpusBase+"/snapshot", "", headersFor(h, t)); status != http.StatusNotFound || !strings.Contains(string(body), "CORPUS_NOT_ACCEPTED") {
			t.Fatalf("snapshot before accept: %d %s", status, body)
		}
	}

	// Format contradictions and invalid UTF-8 are refused, storing nothing.
	status, body = h.stageCorpus(t, corpusBase+"/sources", "bad-ext", "Bad", "pubmed-as-ris.ris", []byte(pubmed.Content))
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("extension contradiction: %d %s", status, body)
	}
	status, body = h.stageCorpus(t, corpusBase+"/sources", "bad-utf8", "Bad", "bad.ris", []byte{0xff, 0xfe, 0x00, 0x41})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid utf-8: %d %s", status, body)
	}

	// Other actor sees nothing.
	other := startResearchHTTP(t, store, "another-local-actor")
	other.login(t)
	if status, _ := other.request(t, "GET", corpusBase+"/sources", "", nil); status != http.StatusNotFound {
		t.Fatalf("other actor sources: %d", status)
	}
	other.close()

	// Accept the corpus.
	accept := func(key string) (int, workspace.CorpusSnapshot, []byte) {
		headers := headersFor(h, t)
		headers["Idempotency-Key"] = key
		headers["Content-Type"] = "application/json"
		st, body := h.request(t, "POST", corpusBase+"/accept", "{}", headers)
		var snapshot workspace.CorpusSnapshot
		_ = json.Unmarshal(body, &snapshot)
		return st, snapshot, body
	}
	status, snapshot, body := accept("accept-1")
	if status != http.StatusCreated {
		t.Fatalf("accept: %d %s", status, body)
	}
	if snapshot.RecordCount != 7 || snapshot.StudyCount != 5 || len(snapshot.Studies) != 5 {
		t.Fatalf("snapshot counts: %+v", snapshot)
	}
	if snapshot.ProtocolFingerprint != protocolFingerprint || snapshot.ProtocolVersion != 1 ||
		snapshot.DedupAlgorithmVersion != "corpus-dedup-v1" || !strings.HasPrefix(snapshot.Fingerprint, "sha256:") {
		t.Fatalf("snapshot binding: %+v", snapshot)
	}
	// Retry with the same key and with a new key returns the one snapshot.
	status, retrySnapshot, body := accept("accept-1")
	if status != http.StatusCreated || retrySnapshot.ID != snapshot.ID || retrySnapshot.Fingerprint != snapshot.Fingerprint {
		t.Fatalf("accept retry same key: %d %s", status, body)
	}
	status, secondSnapshot, body := accept("accept-2")
	if status != http.StatusCreated || secondSnapshot.ID != snapshot.ID || secondSnapshot.Fingerprint != snapshot.Fingerprint {
		t.Fatalf("accept retry new key: %d %s", status, body)
	}
	// Staging after acceptance is refused.
	status, body = h.stageCorpus(t, corpusBase+"/sources", "late-stage", "Late", "late.ris", []byte(ieee.Content))
	if status != http.StatusConflict || !strings.Contains(string(body), "CORPUS_ALREADY_ACCEPTED") {
		t.Fatalf("stage after accept: %d %s", status, body)
	}
	// Snapshot read-back.
	status, body = h.request(t, "GET", corpusBase+"/snapshot", "", headersFor(h, t))
	if status != 200 {
		t.Fatalf("get snapshot: %d %s", status, body)
	}
	var readBack workspace.CorpusSnapshot
	if err := json.Unmarshal(body, &readBack); err != nil || readBack.ID != snapshot.ID || readBack.Fingerprint != snapshot.Fingerprint {
		t.Fatalf("snapshot read-back: %s %v", body, err)
	}

	// Original bytes preserved verbatim in the workspace database.
	dbPath := filepath.ToSlash(filepath.Join(root, ws.ID, "workspace.sqlite"))
	if dbPath[0] != '/' {
		dbPath = "/" + dbPath
	}
	dbURL := url.URL{Scheme: "file", Path: dbPath}
	db, err := sql.Open("sqlite", dbURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var snapshotCount int
	if err := db.QueryRow(`SELECT count(*) FROM corpus_snapshots WHERE review_id=?`, reviewID).Scan(&snapshotCount); err != nil || snapshotCount != 1 {
		t.Fatalf("snapshot count: %d %v", snapshotCount, err)
	}
	for _, source := range []workspace.CorpusSource{pubmedSource, ieeeSource} {
		var raw []byte
		var storedSHA string
		if err := db.QueryRow(`SELECT original_bytes,sha256 FROM corpus_sources WHERE id=?`, source.ID).Scan(&raw, &storedSHA); err != nil {
			t.Fatal(err)
		}
		wantContent := pubmed.Content
		if source.ID == ieeeSource.ID {
			wantContent = ieee.Content
		}
		wantSHA := sha256.Sum256([]byte(wantContent))
		if string(raw) != wantContent || storedSHA != hex.EncodeToString(wantSHA[:]) || source.SHA256 != storedSHA {
			t.Fatalf("original bytes for %s altered", source.Label)
		}
	}

	// BOM-prefixed RIS keeps its first record (separate confirmed review).
	review2, _, _ := confirmedReviewForCorpus(t, store, actor, ws.ID, "bom")
	bomPath := "/api/v1/research/workspaces/" + ws.ID + "/reviews/" + review2 + "/corpus/sources"
	bomContent := append([]byte{0xEF, 0xBB, 0xBF}, []byte(ieee.Content)...)
	status, body = h.stageCorpus(t, bomPath, "stage-bom", ieee.Label, ieee.FileName, bomContent)
	if status != http.StatusCreated {
		t.Fatalf("stage BOM: %d %s", status, body)
	}
	var bomSource workspace.CorpusSource
	if err := json.Unmarshal(body, &bomSource); err != nil || bomSource.RecordCount != 4 || len(bomSource.Records) == 0 ||
		bomSource.Records[0].Title == nil || !strings.Contains(*bomSource.Records[0].Title, "Deep Learning Weed Detection") {
		t.Fatalf("BOM source: %+v %v", bomSource, err)
	}

	// Backup/restore preserves the accepted corpus. Do this before tampering.
	bundle, err := store.Backup(ctx, actor, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Data == nil || !strings.Contains(bundle.Name, ".zip") {
		t.Fatalf("backup package: %+v", bundle)
	}
	receiver, err := workspace.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	receiverActor, err := receiver.LocalActor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	inspection, err := receiver.StageRestore(ctx, receiverActor, bytes.NewReader(bundle.Data), int64(len(bundle.Data)))
	if err != nil {
		t.Fatal(err)
	}
	if inspection.SchemaVersion != workspaceSchemaScreeningForTest {
		t.Fatalf("restored schema version = %d, want %d", inspection.SchemaVersion, workspaceSchemaScreeningForTest)
	}
	if _, err := receiver.ConfirmRestore(ctx, receiverActor, inspection.RestoreID, inspection.ManifestDigest); err != nil {
		t.Fatal(err)
	}
	restoredSnapshot, err := receiver.GetCorpusSnapshot(ctx, receiverActor, ws.ID, reviewID)
	if err != nil || restoredSnapshot.Fingerprint != snapshot.Fingerprint || restoredSnapshot.StudyCount != 5 {
		t.Fatalf("restored snapshot: %+v %v", restoredSnapshot, err)
	}
	restoredSources, err := receiver.ListCorpusSources(ctx, receiverActor, ws.ID, reviewID)
	if err != nil || len(restoredSources) != 2 {
		t.Fatalf("restored sources: %+v %v", restoredSources, err)
	}

	// Tampering with the bound protocol fingerprint refuses acceptance.
	if _, err := db.Exec(`UPDATE protocol_versions SET fingerprint='sha256:tampered' WHERE review_id=?`, review2); err != nil {
		t.Fatal(err)
	}
	headers := headersFor(h, t)
	headers["Idempotency-Key"] = "accept-tampered"
	headers["Content-Type"] = "application/json"
	if status, body := h.request(t, "POST", "/api/v1/research/workspaces/"+ws.ID+"/reviews/"+review2+"/corpus/accept", "{}", headers); status >= 300 {
		_ = body
	} else {
		t.Fatalf("tampered accept succeeded: %d %s", status, body)
	}
}

const workspaceSchemaScreeningForTest = 6

func headersFor(h *researchHTTP, t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{"Origin": h.server.URL, "X-XSRF-TOKEN": h.csrf(t)}
}
