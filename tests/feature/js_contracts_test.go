package feature_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"app/internal/inception"
	"app/internal/workspace"
)

// TestJSContractsMatchGoWireTypes keeps the hand-written TypeScript types in
// resources/js/research/api.ts aligned with the Go structs that produce the
// JSON. Regenerate the fixture after an intentional wire change:
//
//	UPDATE_CONTRACTS=1 go test ./tests/feature -run JSContracts
func TestJSContractsMatchGoWireTypes(t *testing.T) {
	operator := "OR"
	receipt := workspace.Confirmation{
		WorkspaceID:     "WSP-0123456789abcdef0123456789abcdef",
		ReceiptID:       "RCT-0123456789abcdef0123456789abcdef",
		ReviewID:        "REV-0123456789abcdef0123456789abcdef",
		ProtocolVersion: 1,
		EncodingProfile: inception.NativeEncodingProfile,
		Fingerprint:     "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		DraftID:         "DRF-0123456789abcdef0123456789abcdef",
		DraftRevision:   2,
		DraftDigest:     "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		PreviewID:       "PRV-0123456789abcdef0123456789abcdef",
		ActorID:         "ACT-0123456789abcdef0123456789abcdef",
		Acknowledgments: []string{"IMMUTABLE_PROTOCOL_V1"},
		EventID:         "EVT-0123456789abcdef0123456789abcdef",
	}
	inspection := workspace.RestoreInspection{
		RestoreID:          "OP-0123456789abcdef0123456789abcdef",
		WorkspaceID:        "WSP-0123456789abcdef0123456789abcdef",
		WorkspaceName:      "Synthetic review",
		SnapshotAt:         "2026-12-10T10:20:30.123456789Z",
		SchemaVersion:      3,
		CreatedByActor:     "ACT-0123456789abcdef0123456789abcdef",
		PreviousOwner:      "ACT-fedcba9876543210fedcba9876543210",
		ManifestDigest:     "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		PackageDigest:      "1123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		SnapshotDigest:     "2123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		AuditTailSequence:  42,
		AuditTailHash:      "3123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Recovery:           true,
		ReceivingActor:     "ACT-0123456789abcdef0123456789abcdef",
		Requires:           workspace.RestoreConfirmation,
		AccessGrantedLabel: "Local ownership: ACT-0123456789abcdef0123456789abcdef",
	}
	fixtures := map[string]any{
		"workspace": workspace.Workspace{ID: "WSP-0123456789abcdef0123456789abcdef", Name: "Synthetic review", State: "active"},
		"draft": workspace.Draft{
			ID: "DRF-0123456789abcdef0123456789abcdef", Revision: 2, TemplateID: "PRISMA_SLR", TemplateVersion: "1",
			Snapshot: json.RawMessage(`{"intent":{"title":"Synthetic review","research_questions":[{"row_id":"q-1","text":"Question?"}]},"field_origins":{"title":"researcher"}}`),
			Digest:   "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			State:    "draft",
		},
		"preview": workspace.Preview{
			ID: "PRV-0123456789abcdef0123456789abcdef", DraftRevision: 2, TemplateID: "PRISMA_SLR", TemplateVersion: "1",
			CompilerVersion: "native-v1", EncodingProfile: inception.NativeEncodingProfile,
			Fingerprint:    "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			CanonicalBytes: []byte(`{"protocol_id":"PRO-example"}`),
			Effective: []inception.EffectiveField{{
				Path: "/search_strategy/language_scope", Value: inception.LanguageScope{Mode: "restricted", Languages: []string{"en"}},
				Origin: "template", Label: "English only · Template default",
			}},
			SearchPlan: inception.SearchPlan{
				Concepts:     []inception.Concept{{Text: "weed mapping", Synonyms: []string{"weed detection"}, Operator: &operator}},
				QuerySummary: "weed mapping OR weed detection",
			},
			QuestionReferences:      []inception.QuestionRef{{SourceRowID: "q-1", CanonicalID: "RQ1"}},
			Status:                  "Planned, not run",
			Warnings:                []string{},
			RequiredAcknowledgments: []string{"IMMUTABLE_PROTOCOL_V1"},
			ExpiresAt:               "2026-12-10T12:30:00Z",
		},
		"confirmation": receipt,
		"protocol": workspace.Protocol{
			Confirmation: receipt, CanonicalBytes: []byte(`{"protocol_id":"PRO-example"}`),
			Fingerprint: receipt.Fingerprint, EncodingProfile: inception.NativeEncodingProfile, Status: inception.PlannedStatus,
		},
		"restore_inspection": inspection,
		"restore_status": workspace.RestoreStatus{
			RestoreInspection: inspection, State: "published",
			Workspace:       workspace.Workspace{ID: inspection.WorkspaceID, Name: inspection.WorkspaceName, State: "active"},
			RecoveryEventID: "EVT-0123456789abcdef0123456789abcdef", GrantedTo: inspection.ReceivingActor,
		},
		"verification": workspace.AuditVerification{
			Scope: "full", TailSequence: 3,
			TailHash:         "3123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			CheckpointStatus: "not_available",
		},
	}
	encoded, err := json.Marshal(fixtures)
	if err != nil {
		t.Fatal(err)
	}
	var want any
	if err = json.Unmarshal(encoded, &want); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", "resources", "js", "research", "contracts.json")
	if os.Getenv("UPDATE_CONTRACTS") == "1" {
		pretty, err := json.MarshalIndent(fixtures, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, append(pretty, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run UPDATE_CONTRACTS=1 go test ./tests/feature -run JSContracts)", err)
	}
	var got any
	if err = json.Unmarshal(onDisk, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TypeScript contract fixture is stale; run UPDATE_CONTRACTS=1 go test ./tests/feature -run JSContracts")
	}
}
