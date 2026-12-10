package researchworkspaces

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

type previewInput struct {
	ExpectedRevision int `json:"expected_revision"`
}

type confirmationInput struct {
	PreviewID       string   `json:"preview_id"`
	Fingerprint     string   `json:"fingerprint"`
	Acknowledgments []string `json:"acknowledgments"`
}

// decodeCommand rejects duplicate and unknown fields as well as trailing values.
func decodeCommand(body []byte, fields map[string]any) error {
	d := json.NewDecoder(bytes.NewReader(body))
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return fmt.Errorf("expected object")
	}
	seen := make(map[string]bool, len(fields))
	for d.More() {
		t, err = d.Token()
		if err != nil {
			return err
		}
		name, ok := t.(string)
		target, allowed := fields[name]
		if !ok || !allowed || seen[name] {
			return fmt.Errorf("duplicate or unknown field")
		}
		seen[name] = true
		var raw json.RawMessage
		if err = d.Decode(&raw); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, target) != nil {
			return fmt.Errorf("invalid field")
		}
	}
	if _, err = d.Token(); err != nil {
		return err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("expected one object")
	}
	return nil
}
