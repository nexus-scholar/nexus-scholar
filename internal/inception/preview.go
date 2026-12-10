package inception

import (
	"encoding/json"
	"errors"
	"strings"
)

// CompileDraftSnapshot compiles an immutable editable snapshot with identity
// allocated by the server. The caller must verify the stored template pin is
// PRISMA_SLR version 1 before calling.
func CompileDraftSnapshot(raw []byte, protocolID, genesisTimestamp string) (NativePreview, error) {
	if err := ValidateDraftSnapshot(raw); err != nil {
		return NativePreview{}, err
	}
	var snapshot struct {
		Intent json.RawMessage `json:"intent"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return NativePreview{}, err
	}
	in, err := DecodeNative(snapshot.Intent)
	if err != nil {
		return NativePreview{}, err
	}
	if in.Playbook != "" && in.Playbook != "PRISMA_SLR" {
		return NativePreview{}, invalid("playbook_type", "must match the pinned Systematic template")
	}
	in.Playbook = "PRISMA_SLR"
	in.ID, in.Timestamp = protocolID, genesisTimestamp

	if strings.TrimSpace(protocolID) == "" {
		return NativePreview{}, invalid("protocol_id", "server-allocated protocol ID is required")
	}
	// Report missing editable values against the fields the researcher can fix.
	for _, field := range []struct{ name, value string }{
		{"project_slug", in.Slug},
		{"unit_of_analysis", in.Unit},
		{"epistemological_rationale", in.Rationale},
		{"title", in.Title},
		{"lead_researcher", in.Lead},
	} {
		if strings.TrimSpace(field.value) == "" {
			return NativePreview{}, invalid(field.name, "is required")
		}
	}
	if !slug.MatchString(in.Slug) {
		return NativePreview{}, invalid("project_slug", "must be a valid project slug")
	}
	for _, field := range []struct {
		name string
		size int
	}{
		{"research_questions", len(in.Questions)},
		{"core_concepts", len(in.Concepts)},
		{"inclusion_criteria", len(in.Includes)},
		{"exclusion_criteria", len(in.Excludes)},
	} {
		if field.size == 0 {
			return NativePreview{}, invalid(field.name, "at least one is required")
		}
	}
	for _, group := range []struct {
		name  string
		items []Criterion
	}{{"inclusion_criteria", in.Includes}, {"exclusion_criteria", in.Excludes}} {
		for _, item := range group.items {
			if strings.TrimSpace(item.Text) == "" {
				return NativePreview{}, invalid(group.name, "criterion text cannot be empty")
			}
		}
	}
	preview, err := CompileNative(in)
	var fieldErr *Invalid
	if errors.As(err, &fieldErr) {
		switch fieldErr.Field {
		case "search_strategy":
			return NativePreview{}, invalid("target_databases", fieldErr.Message)
		case "date_range":
			return NativePreview{}, invalid("start_year", fieldErr.Message)
		case "target_candidate_pool_size":
			return NativePreview{}, invalid("pool_min", fieldErr.Message)
		}
	}
	return preview, err
}
