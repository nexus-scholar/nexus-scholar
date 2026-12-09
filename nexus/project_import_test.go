package nexus

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
)

func TestNativeFixturePreservesAndVerifiesEverySourceFile(t *testing.T) {
	raw, err := os.ReadFile("fixtures/native-open-project.nexus.json")
	if err != nil {
		t.Fatal(err)
	}
	m, entries, err := validateNativeBundle(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyNativeLineage(raw, m); err != nil {
		t.Fatal(err)
	}
	var env nativeEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		b, err := base64.StdEncoding.Strict().DecodeString(env.Files[entry.Path])
		if err != nil {
			t.Fatalf("decode %s: %v", entry.Path, err)
		}
		if len(b) != entry.Size || digest(b) != entry.SHA {
			t.Fatalf("source bytes were not preserved for %s", entry.Path)
		}
	}
}

func TestNativeBundleRejectsTamperedFileAndManifest(t *testing.T) {
	raw, err := os.ReadFile("fixtures/native-open-project.nexus.json")
	if err != nil {
		t.Fatal(err)
	}
	var env nativeEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	for path, value := range env.Files {
		decoded, err := base64.StdEncoding.Strict().DecodeString(value)
		if err != nil {
			t.Fatal(err)
		}
		decoded[0] ^= 1
		env.Files[path] = base64.StdEncoding.EncodeToString(decoded)
		break
	}
	tampered, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := validateNativeBundle(tampered); err == nil {
		t.Fatal("tampered file passed validation")
	}

	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	env.ManifestSHA = "sha256:" + string(make([]byte, 64))
	tampered, err = json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := validateNativeBundle(tampered); err == nil {
		t.Fatal("tampered manifest binding passed validation")
	}
}
