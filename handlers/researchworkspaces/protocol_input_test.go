package researchworkspaces

import "testing"

func TestDecodeCommand(t *testing.T) {
	for _, tt := range []struct {
		body string
		ok   bool
	}{
		{`{"expected_revision":1}`, true},
		{`{"expected_revision":null}`, false},
		{`{"expected_revision":1,"expected_revision":2}`, false},
		{`{"expected_revision":1,"actor":"other"}`, false},
		{`{"expected_revision":1} {}`, false},
		{`[]`, false},
		{`{"expected_revision":"1"}`, false},
	} {
		var input previewInput
		err := decodeCommand([]byte(tt.body), map[string]any{"expected_revision": &input.ExpectedRevision})
		if (err == nil) != tt.ok {
			t.Errorf("decodeCommand(%s): %v", tt.body, err)
		}
	}
}
