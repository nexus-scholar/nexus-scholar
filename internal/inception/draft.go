package inception

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"
)

// ValidateDraftSnapshot validates editable structure without requiring readiness.
func ValidateDraftSnapshot(raw []byte) error {
	if !utf8.Valid(raw) {
		return invalid("snapshot", "must be UTF-8 JSON")
	}
	if err := uniqueJSON(json.NewDecoder(bytes.NewReader(raw))); err != nil {
		return invalid("snapshot", err.Error())
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil || envelope == nil {
		return invalid("snapshot", "must be an object")
	}
	for key := range envelope {
		if key != "intent" && key != "field_origins" {
			return invalid("snapshot", "unknown field "+key)
		}
	}
	var snapshot struct {
		Intent       json.RawMessage   `json:"intent"`
		FieldOrigins map[string]string `json:"field_origins"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&snapshot); err != nil {
		return invalid("snapshot", err.Error())
	}
	if d.Decode(new(any)) != io.EOF {
		return invalid("snapshot", "expected one JSON object")
	}
	var intentObject map[string]json.RawMessage
	if json.Unmarshal(snapshot.Intent, &intentObject) != nil || intentObject == nil {
		return invalid("snapshot.intent", "must be an object")
	}
	for _, field := range []string{"protocol_id", "genesis_timestamp"} {
		if _, exists := intentObject[field]; exists {
			return invalid("snapshot.intent."+field, "is allocated by the server")
		}
	}
	if snapshot.FieldOrigins == nil {
		return invalid("snapshot.field_origins", "must be an object")
	}
	if err := exactDraftFields(snapshot.Intent, reflect.TypeOf(Intent{})); err != nil {
		return invalid("snapshot.intent", err.Error())
	}
	for path, origin := range snapshot.FieldOrigins {
		if strings.TrimSpace(path) == "" || (origin != "researcher" && origin != "template") {
			return invalid("snapshot.field_origins", "origins require a nonempty field path and researcher or template")
		}
	}
	intent, err := DecodeNative(snapshot.Intent)
	if err != nil {
		return err
	}
	var hasScope, hasLanguages bool
	for key := range intentObject {
		switch {
		case strings.EqualFold(key, "language_scope"):
			hasScope = true
		case strings.EqualFold(key, "languages"):
			hasLanguages = true
		}
	}
	if hasLanguages {
		return invalid("languages", "native drafts use language_scope")
	}
	if hasScope {
		if _, err := validateLanguageScope(*intent.LanguageScope, "researcher"); err != nil {
			return err
		}
	}
	ids := make(map[string]bool, len(intent.Questions))
	for _, question := range intent.Questions {
		if strings.TrimSpace(question.RowID) == "" || ids[question.RowID] {
			return invalid("research_questions", "each question requires a unique row_id")
		}
		ids[question.RowID] = true
	}
	for _, group := range []struct {
		field string
		items []Criterion
	}{{"inclusion_criteria", intent.Includes}, {"exclusion_criteria", intent.Excludes}} {
		for _, criterion := range group.items {
			for _, id := range criterion.RQs {
				if !ids[id] {
					return invalid(group.field, "maps_to_rqs contains an unknown question row_id")
				}
			}
		}
	}
	return nil
}

func exactDraftFields(raw json.RawMessage, typ reflect.Type) error {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	switch typ.Kind() {
	case reflect.Struct:
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return err
		}
		allowed := make(map[string]reflect.Type, typ.NumField())
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name != "" && name != "-" {
				allowed[name] = field.Type
			}
		}
		for name, value := range fields {
			fieldType, ok := allowed[name]
			if !ok {
				return invalid("intent", "unknown field "+name)
			}
			if err := exactDraftFields(value, fieldType); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return err
		}
		for _, item := range items {
			if err := exactDraftFields(item, typ.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}
