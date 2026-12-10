package inception

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func fixtureSnapshot(t *testing.T, name string) ([]byte, string, string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name + ".intent.json")
	if err != nil {
		t.Fatal(err)
	}
	var intent map[string]json.RawMessage
	if err := json.Unmarshal(raw, &intent); err != nil {
		t.Fatal(err)
	}
	var id, timestamp string
	json.Unmarshal(intent["protocol_id"], &id)
	json.Unmarshal(intent["genesis_timestamp"], &timestamp)
	delete(intent, "protocol_id")
	delete(intent, "genesis_timestamp")
	snapshot, err := json.Marshal(map[string]any{"intent": intent, "field_origins": map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot, id, timestamp
}

func TestCompileDraftSnapshotGoldens(t *testing.T) {
	for _, name := range []string{"native-unrestricted", "native-restricted", "native-template-default"} {
		t.Run(name, func(t *testing.T) {
			snapshot, id, timestamp := fixtureSnapshot(t, name)
			result, err := CompileDraftSnapshot(snapshot, id, timestamp)
			if err != nil {
				t.Fatal(err)
			}
			golden, err := os.ReadFile("testdata/" + name + ".protocol.json")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(result.Protocol, bytes.TrimSpace(golden)) {
				t.Fatal("canonical bytes differ from fixture")
			}
			if result.Fingerprint != fmt.Sprintf("sha256:%x", sha256.Sum256(result.Protocol)) {
				t.Fatal("fingerprint does not match exact bytes")
			}
			if result.Status != PlannedStatus || result.TemplateVersion != 1 || result.EncodingProfile != NativeEncodingProfile {
				t.Fatalf("unexpected preview: %+v", result)
			}
			if name == "native-unrestricted" {
				if result.Effective[0].Origin != "researcher" || result.Effective[0].Label != "No language restriction" || !strings.Contains(result.SearchPlan.QuerySummary, "crop row segmentation") || len(result.QuestionRefs) != 2 {
					t.Fatalf("missing preview provenance: %+v", result)
				}
			}
			if name == "native-template-default" && (result.Effective[0].Origin != "template" || result.Effective[0].Label != "English only · Template default") {
				t.Fatalf("missing template provenance: %+v", result.Effective)
			}
		})
	}
}

func TestCompileDraftSnapshotReadinessAndAuthority(t *testing.T) {
	for _, tc := range []struct{ intent, field string }{
		{`{}`, "project_slug"},
		{`{"project_slug":"valid"}`, "unit_of_analysis"},
		{`{"project_slug":"valid","unit_of_analysis":"studies"}`, "epistemological_rationale"},
		{`{"project_slug":"valid","unit_of_analysis":"studies","epistemological_rationale":"rationale"}`, "title"},
		{`{"project_slug":"valid","unit_of_analysis":"studies","epistemological_rationale":"rationale","title":"Review"}`, "lead_researcher"},
		{`{"playbook_type":"RAPID_EVIDENCE"}`, "playbook_type"},
		{`{"protocol_id":"forged"}`, "snapshot.intent.protocol_id"},
		{`{"genesis_timestamp":"forged"}`, "snapshot.intent.genesis_timestamp"},
	} {
		_, err := CompileDraftSnapshot([]byte(`{"intent":`+tc.intent+`,"field_origins":{}}`), "server-id", "2026-12-09T00:00:00Z")
		var invalid *Invalid
		if !errors.As(err, &invalid) || invalid.Field != tc.field {
			t.Fatalf("intent %s: got %v, want field %s", tc.intent, err, tc.field)
		}
	}
}

func TestCompileDraftSnapshotRejectsConflictingPlaybookAndServerIdentity(t *testing.T) {
	snapshot, id, timestamp := fixtureSnapshot(t, "native-unrestricted")
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(snapshot, &envelope); err != nil {
		t.Fatal(err)
	}
	var intent map[string]json.RawMessage
	if err := json.Unmarshal(envelope["intent"], &intent); err != nil {
		t.Fatal(err)
	}
	intent["playbook_type"] = json.RawMessage(`"RAPID_EVIDENCE"`)
	envelope["intent"], _ = json.Marshal(intent)
	conflicting, _ := json.Marshal(envelope)
	for _, tc := range []struct {
		snapshot  []byte
		id, stamp string
		field     string
	}{
		{conflicting, id, timestamp, "playbook_type"},
		{snapshot, "", timestamp, "protocol_id"},
		{snapshot, id, "not-a-timestamp", "genesis_timestamp"},
	} {
		_, err := CompileDraftSnapshot(tc.snapshot, tc.id, tc.stamp)
		var fieldErr *Invalid
		if !errors.As(err, &fieldErr) || fieldErr.Field != tc.field {
			t.Fatalf("got %v, want field %s", err, tc.field)
		}
	}
}

func TestCompileDraftSnapshotDefaultsSystematic(t *testing.T) {
	snapshot, id, timestamp := fixtureSnapshot(t, "native-unrestricted")
	var envelope map[string]json.RawMessage
	json.Unmarshal(snapshot, &envelope)
	var intent map[string]json.RawMessage
	json.Unmarshal(envelope["intent"], &intent)
	delete(intent, "playbook_type")
	envelope["intent"], _ = json.Marshal(intent)
	snapshot, _ = json.Marshal(envelope)
	result, err := CompileDraftSnapshot(snapshot, id, timestamp)
	if err != nil || !bytes.Contains(result.Protocol, []byte(`"playbook_type":"PRISMA_SLR"`)) {
		t.Fatalf("default Systematic: %s, %v", result.Protocol, err)
	}
}

func TestCompileDraftSnapshotLanguageOrigin(t *testing.T) {
	for _, tc := range []struct {
		fixture, origin, wantOrigin, wantLabel string
	}{
		{"native-unrestricted", "template", "researcher", "No language restriction"},
		{"native-unrestricted", "researcher", "researcher", "No language restriction"},
		{"native-unrestricted", "", "researcher", "No language restriction"},
		{"native-restricted", "template", "researcher", "en, fr"},
		{"native-restricted", "researcher", "researcher", "en, fr"},
		{"native-restricted", "", "researcher", "en, fr"},
		{"native-template-default", "researcher", "template", "English only · Template default"},
		{"native-template-default", "template", "template", "English only · Template default"},
		{"native-template-default", "", "template", "English only · Template default"},
	} {
		t.Run(tc.fixture+"/"+tc.origin, func(t *testing.T) {
			snapshot, id, timestamp := fixtureSnapshot(t, tc.fixture)
			var envelope map[string]json.RawMessage
			if err := json.Unmarshal(snapshot, &envelope); err != nil {
				t.Fatal(err)
			}
			origins := map[string]string{}
			if tc.origin != "" {
				origins["language_scope"] = tc.origin
			}
			envelope["field_origins"], _ = json.Marshal(origins)
			snapshot, _ = json.Marshal(envelope)
			preview, err := CompileDraftSnapshot(snapshot, id, timestamp)
			if err != nil {
				t.Fatal(err)
			}
			if field := preview.Effective[0]; field.Origin != tc.wantOrigin || field.Label != tc.wantLabel {
				t.Fatalf("got origin %q and label %q, want %q and %q", field.Origin, field.Label, tc.wantOrigin, tc.wantLabel)
			}
		})
	}
}
