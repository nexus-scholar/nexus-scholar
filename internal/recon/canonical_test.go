package recon

import "testing"

func TestCanonicalJSONMatchesPythonCanonicalization(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  string
	}{
		{
			name:  "keys sorted and separators compact",
			value: map[string]any{"b": 1, "a": []any{1, 2}},
			want:  `{"a":[1,2],"b":1}`,
		},
		{
			name:  "unicode kept literal and python escapes",
			value: map[string]any{"z": "café <&>", "a": "tab\tnewline\nquote\"backslash\\"},
			want:  "{\"a\":\"tab\\tnewline\\nquote\\\"backslash\\\\\",\"z\":\"café <&>\"}",
		},
		{
			name:  "null bool number and list",
			value: map[string]any{"n": nil, "f": 0.65, "t": true, "list": []any{"x", "é"}},
			want:  `{"f":0.65,"list":["x","é"],"n":null,"t":true}`,
		},
		{
			name:  "control characters escaped like python",
			value: map[string]any{"c": "a\b\f\r\x01\x1f"},
			want:  `{"c":"a\b\f\r\u0001\u001f"}`,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, err := CanonicalJSON(test.value)
			if err != nil {
				t.Fatalf("CanonicalJSON: %v", err)
			}
			if string(got) != test.want {
				t.Fatalf("canonical JSON mismatch\n got: %s\nwant: %s", got, test.want)
			}
		})
	}
}

func TestCanonicalizeRejectsTrailingData(t *testing.T) {
	if _, err := canonicalizeJSON([]byte(`1 2`)); err == nil {
		t.Fatal("expected an error for trailing data")
	}
	if _, err := canonicalizeJSON([]byte(`{`)); err == nil {
		t.Fatal("expected an error for malformed JSON")
	}
}

func TestCanonicalJSONDigestMatchesPython(t *testing.T) {
	canonical, err := CanonicalJSON(map[string]any{"b": 1, "a": []any{1, 2}})
	if err != nil {
		t.Fatalf("CanonicalJSON: %v", err)
	}
	const want = "sha256:94a786c3662bc7beeb598efa7d8cb58d7bea25d6c275ea9785a0230ff1f8c2ba"
	if got := sha256Digest(canonical); got != want {
		t.Fatalf("digest = %s, want %s", got, want)
	}
}
