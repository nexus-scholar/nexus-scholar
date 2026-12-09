package inception

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, e := os.ReadFile("testdata/" + path)
	if e != nil {
		t.Fatal(e)
	}
	return data
}
func TestPinnedPythonConformance(t *testing.T) {
	for _, name := range []string{"systematic", "scoping", "rapid", "advanced"} {
		t.Run(name, func(t *testing.T) {
			in, e := Decode(read(t, name+".intent.json"))
			if e != nil {
				t.Fatal(e)
			}
			out, e := Compile(in)
			if e != nil {
				t.Fatal(e)
			}
			want := read(t, name+".protocol.json")
			if !bytes.Equal(out.Protocol, want) {
				t.Fatalf("canonical bytes changed\n  Go: %s\n  Py: %s", out.Protocol, want)
			}
			if out.Fingerprint != strings.TrimSpace(string(read(t, name+".sha256"))) {
				t.Fatal("fingerprint differs from Python")
			}
		})
	}
}
func TestIntentRefusals(t *testing.T) {
	for _, raw := range []string{`{"playbook_type":"a","playbook_type":"b"}`, `{"research_questions":[{"text":"a","text":"b"}]}`, `{"unrecognized":true}`, `{} {}`} {
		if _, e := Decode([]byte(raw)); e == nil {
			t.Fatalf("accepted bad input: %s", raw)
		}
	}
	in, e := Decode(read(t, "systematic.intent.json"))
	if e != nil {
		t.Fatal(e)
	}
	in.Includes[0].RQs = []string{"RQ55"}
	if _, e = Compile(in); e == nil {
		t.Fatal("accepted bad RQ link")
	}
	in.Playbook = "DESIGN_SCIENCE"
	if _, e = Compile(in); e == nil {
		t.Fatal("accepted unsupported template")
	}
}
