package inception

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const NativeEncodingProfile = "nexus-native-protocol-v1"
const PlannedStatus = "Planned, not run"

type Template struct {
	ID        string  `json:"id"`
	Version   int     `json:"version"`
	Label     string  `json:"label"`
	Purpose   string  `json:"purpose"`
	Reporting string  `json:"reporting"`
	Paradigm  string  `json:"primary_paradigm"`
	Framework string  `json:"trustworthiness_framework"`
	Weeks     int     `json:"timeline_weeks"`
	PoolMin   int     `json:"pool_min"`
	PoolMax   int     `json:"pool_max"`
	TwoTier   bool    `json:"two_tier_screening"`
	COI       bool    `json:"coi_and_funding_audit_required"`
	Repro     bool    `json:"reproducibility_das_cas_check"`
	Trust     float64 `json:"minimum_trust_score_threshold"`
	// DefaultLanguageScope is the pinned template's language rule used when a
	// native draft leaves the scope unset. It is not part of the legacy
	// templates payload.
	DefaultLanguageScope *LanguageScope `json:"-"`
}

func Templates() []Template {
	englishOnly := func() *LanguageScope {
		return &LanguageScope{Mode: "restricted", Languages: []string{"en"}}
	}
	return []Template{
		{"PRISMA_SLR", 1, "Systematic literature review", "Answer a focused question with a reproducible search and explicit eligibility.", "prisma-2020", "Positivist", "PRISMA 2020", 12, 500, 2000, true, true, true, 6, englishOnly()},
		{"SCOPING_REVIEW", 1, "Scoping review", "Map the evidence, concepts and gaps across a broader topic.", "prisma-scr", "Pragmatist / Mixed Methods", "JBI Scoping Review Framework", 6, 200, 1000, true, true, true, 5, englishOnly()},
		{"RAPID_EVIDENCE", 1, "Rapid evidence review", "Answer a focused question quickly. State what was narrowed or omitted and why.", "prisma-2020", "Positivist", "REA Guidelines", 2, 50, 200, false, false, false, 5, englishOnly()},
	}
}
func template(id string) (Template, bool) {
	for _, t := range Templates() {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

type LanguageScope struct {
	Mode      string   `json:"mode"`
	Languages []string `json:"languages,omitempty"`
}

type Question struct {
	RowID     string  `json:"row_id,omitempty"`
	Text      string  `json:"text"`
	Facet     string  `json:"target_facet"`
	Synthesis *string `json:"synthesis_type"`
	Evidence  string  `json:"required_evidence_type"`
}
type Criterion struct {
	Text   string   `json:"criterion"`
	RQs    []string `json:"maps_to_rqs"`
	Reason *string  `json:"reason_category"`
}
type Concept struct {
	Text     string   `json:"concept"`
	Synonyms []string `json:"synonyms"`
	Operator *string  `json:"boolean_operator"`
}
type Dimension struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Section     *string `json:"target_section_category"`
	DataType    *string `json:"data_type"`
	Required    bool    `json:"required"`
	Fallback    *string `json:"fallback_value"`
}
type Intent struct {
	ID            string         `json:"protocol_id"`
	Timestamp     string         `json:"genesis_timestamp"`
	Slug          string         `json:"project_slug"`
	Playbook      string         `json:"playbook_type"`
	Title         string         `json:"title"`
	Lead          string         `json:"lead_researcher"`
	Venue         string         `json:"target_venue_type"`
	Weeks         *int           `json:"timeline_weeks"`
	Primary       *string        `json:"primary_paradigm"`
	Secondary     *string        `json:"secondary_paradigm"`
	Unit          string         `json:"unit_of_analysis"`
	Framework     *string        `json:"trustworthiness_framework"`
	Rationale     string         `json:"epistemological_rationale"`
	Incompatible  []string       `json:"incompatible_concepts"`
	Questions     []Question     `json:"research_questions"`
	Concepts      []Concept      `json:"core_concepts"`
	Databases     []string       `json:"target_databases"`
	Start         *int           `json:"start_year"`
	End           *int           `json:"end_year"`
	Languages     []string       `json:"languages"`
	LanguageScope *LanguageScope `json:"language_scope,omitempty"`
	QueryText     *string        `json:"query_text,omitempty"`
	OpenAccess    *bool          `json:"open_access_preferred"`
	PoolMin       *int           `json:"pool_min"`
	PoolMax       *int           `json:"pool_max"`
	Seeds         []string       `json:"golden_seeds"`
	Includes      []Criterion    `json:"inclusion_criteria"`
	Excludes      []Criterion    `json:"exclusion_criteria"`
	TwoTier       *bool          `json:"two_tier_screening"`
	Dimensions    []Dimension    `json:"matrix_dimensions"`
	Retractions   *bool          `json:"retraction_check_required"`
	COI           *bool          `json:"coi_and_funding_audit_required"`
	Repro         *bool          `json:"reproducibility_das_cas_check"`
	Trust         *float64       `json:"minimum_trust_score_threshold"`
}
type Result struct {
	Protocol        json.RawMessage `json:"protocol"`
	Fingerprint     string          `json:"protocol_fingerprint"`
	TemplateVersion int             `json:"template_version"`
}

type ResolvedLanguageScope struct {
	LanguageScope
	Origin string `json:"origin"`
	Label  string `json:"label"`
}

type EffectiveField struct {
	Path   string        `json:"path"`
	Value  LanguageScope `json:"value"`
	Origin string        `json:"origin"`
	Label  string        `json:"label"`
}

type QuestionRef struct {
	SourceRowID string `json:"source_row_id"`
	CanonicalID string `json:"canonical_id"`
}

type SearchPlan struct {
	Concepts     []Concept `json:"concepts"`
	QuerySummary string    `json:"query_summary"`
}

type NativePreview struct {
	EncodingProfile string           `json:"encoding_profile"`
	Protocol        json.RawMessage  `json:"protocol"`
	Fingerprint     string           `json:"protocol_fingerprint"`
	TemplateVersion int              `json:"template_version"`
	Effective       []EffectiveField `json:"effective"`
	SearchPlan      SearchPlan       `json:"search_plan"`
	QuestionRefs    []QuestionRef    `json:"question_references"`
	Status          string           `json:"status"`
}

type compiledExtras struct {
	scope    ResolvedLanguageScope
	refs     []QuestionRef
	concepts []Concept
}

type Invalid struct{ Field, Message string }

func (i *Invalid) Error() string      { return i.Field + ": " + i.Message }
func invalid(field, msg string) error { return &Invalid{field, msg} }
func with[T any](x *T, d T) T {
	if x != nil {
		return *x
	}
	return d
}
func array[T any](x []T) []T {
	if x == nil {
		return []T{}
	}
	return x
}
func orArray[T any](x, d []T) []T {
	if x == nil {
		return d
	}
	return x
}

var slug = regexp.MustCompile("^[a-z0-9]+(?:[-_][a-z0-9]+)*$")

func allowed(x string, xs ...string) bool {
	for _, s := range xs {
		if s == x {
			return true
		}
	}
	return false
}
func Decode(raw []byte) (Intent, error) {
	return decode(raw, false)
}

func DecodeNative(raw []byte) (Intent, error) {
	return decode(raw, true)
}

func decode(raw []byte, native bool) (Intent, error) {
	var in Intent
	if !utf8.Valid(raw) {
		return in, invalid("intent", "must be UTF-8 JSON")
	}
	// Refuse duplicate JSON keys; otherwise Go silently keeps the last value.
	if err := uniqueJSON(json.NewDecoder(bytes.NewReader(raw))); err != nil {
		return in, invalid("intent", err.Error())
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		return in, invalid("intent", err.Error())
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return in, invalid("intent", "expected one JSON object")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return in, invalid("intent", err.Error())
	}
	for key, value := range fields {
		switch {
		case strings.EqualFold(key, "query_text"):
			return in, invalid("query_text", "opaque query text is not supported")
		case strings.EqualFold(key, "language_scope"):
			if !native {
				return in, invalid("language_scope", "language_scope requires the native encoding profile")
			}
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return in, invalid("language_scope", "must not be null")
			}
			if in.LanguageScope != nil && in.LanguageScope.Mode == "unrestricted" {
				var scope map[string]json.RawMessage
				if err := json.Unmarshal(value, &scope); err != nil {
					return in, invalid("language_scope", err.Error())
				}
				for name := range scope {
					if strings.EqualFold(name, "languages") {
						return in, invalid("language_scope", "unrestricted scope must not list languages")
					}
				}
			}
		case !native && strings.EqualFold(key, "research_questions"):
			var questions []map[string]json.RawMessage
			if err := json.Unmarshal(value, &questions); err != nil {
				return in, invalid("research_questions", err.Error())
			}
			for _, question := range questions {
				for name := range question {
					if strings.EqualFold(name, "row_id") {
						return in, invalid("research_questions", "row_id requires the native encoding profile")
					}
				}
			}
		}
	}
	return in, nil
}
func uniqueJSON(d *json.Decoder) error {
	t, e := d.Token()
	if e != nil {
		return e
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			k, e := d.Token()
			if e != nil {
				return e
			}
			s := k.(string)
			if seen[s] {
				return fmt.Errorf("duplicate key %q", s)
			}
			seen[s] = true
			if e = uniqueJSON(d); e != nil {
				return e
			}
		}
	case json.Delim('['):
		for d.More() {
			if e = uniqueJSON(d); e != nil {
				return e
			}
		}
	default:
		return nil
	}
	_, e = d.Token()
	return e
}

// Compile is pure. It accepts the native protocol-kit intent contract for three
// playbooks. Timestamp and protocol ID are explicit inputs, not wall-clock state.
// Compile preserves the legacy Python-compatible encoding profile.
func Compile(in Intent) (Result, error) {
	res, _, e := compile(in, false)
	return res, e
}

// CompileNative compiles the nexus-native-protocol-v1 profile: resolved
// language_scope, stable question row IDs projected to RQ1..RQn, and a
// transport-neutral preview whose status stays outside the canonical bytes.
func CompileNative(in Intent) (NativePreview, error) {
	var zero NativePreview
	res, extras, e := compile(in, true)
	if e != nil {
		return zero, e
	}
	return NativePreview{
		EncodingProfile: NativeEncodingProfile,
		Protocol:        res.Protocol,
		Fingerprint:     res.Fingerprint,
		TemplateVersion: res.TemplateVersion,
		Effective: []EffectiveField{{
			Path:   "/search_strategy/language_scope",
			Value:  extras.scope.LanguageScope,
			Origin: extras.scope.Origin,
			Label:  extras.scope.Label,
		}},
		SearchPlan:   SearchPlan{Concepts: extras.concepts, QuerySummary: QuerySummary(extras.concepts)},
		QuestionRefs: extras.refs,
		Status:       PlannedStatus,
	}, nil
}

func compile(in Intent, native bool) (Result, compiledExtras, error) {
	var zero Result
	t, ok := template(in.Playbook)
	if !ok {
		return zero, compiledExtras{}, invalid("playbook_type", "choose a supported review template")
	}
	if in.QueryText != nil {
		return zero, compiledExtras{}, invalid("query_text", "opaque query text is not part of a structured search plan")
	}
	if !native && in.LanguageScope != nil {
		return zero, compiledExtras{}, invalid("language_scope", "language_scope requires the native encoding profile")
	}
	if !native {
		for _, q := range in.Questions {
			if q.RowID != "" {
				return zero, compiledExtras{}, invalid("research_questions", "row_id requires the native encoding profile")
			}
		}
	}
	if strings.TrimSpace(in.ID) == "" || !slug.MatchString(in.Slug) {
		return zero, compiledExtras{}, invalid("identity", "protocol ID and valid project slug are required")
	}
	timestamp, e := time.Parse(time.RFC3339Nano, in.Timestamp)
	if e != nil {
		return zero, compiledExtras{}, invalid("genesis_timestamp", "expected a pinned RFC3339 UTC timestamp")
	}
	_, offset := timestamp.Zone()
	if offset != 0 {
		return zero, compiledExtras{}, invalid("genesis_timestamp", "must be UTC")
	}
	if strings.TrimSpace(in.Unit) == "" || strings.TrimSpace(in.Rationale) == "" {
		return zero, compiledExtras{}, invalid("epistemology", "unit of analysis and rationale are required")
	}
	paradigms := []string{"Positivist", "Interpretivist", "Design Science", "Pragmatist / Mixed Methods"}
	if !allowed(with(in.Primary, t.Paradigm), paradigms...) || (in.Secondary != nil && !allowed(*in.Secondary, paradigms...)) {
		return zero, compiledExtras{}, invalid("primary_paradigm", "unsupported paradigm")
	}
	if len(in.Questions) == 0 || len(in.Concepts) == 0 || len(in.Includes) == 0 || len(in.Excludes) == 0 {
		return zero, compiledExtras{}, invalid("intent", "research questions, concepts, inclusion and exclusion criteria are required")
	}
	if in.Start != nil && in.End != nil && *in.Start > *in.End {
		return zero, compiledExtras{}, invalid("date_range", "start year exceeds end year")
	}
	low, high := with(in.PoolMin, t.PoolMin), with(in.PoolMax, t.PoolMax)
	if low < 0 || high < low {
		return zero, compiledExtras{}, invalid("target_candidate_pool_size", "invalid pool range")
	}
	trust := with(in.Trust, t.Trust)
	if math.IsNaN(trust) || math.IsInf(trust, 0) || trust < 0 || trust > 10 {
		return zero, compiledExtras{}, invalid("minimum_trust_score_threshold", "must be between 0 and 10")
	}
	weeks := with(in.Weeks, t.Weeks)
	if weeks < 1 {
		return zero, compiledExtras{}, invalid("timeline_weeks", "must be positive")
	}
	var extras compiledExtras
	var languageKey, languageValue any
	if native {
		scope, scopeErr := resolveLanguageScope(t, in)
		if scopeErr != nil {
			return zero, compiledExtras{}, scopeErr
		}
		extras.scope = scope
		languageKey, languageValue = "language_scope", languageScopeObject(scope.LanguageScope)
	} else {
		languages := orArray(in.Languages, []string{"en"})
		if len(languages) == 0 {
			return zero, compiledExtras{}, invalid("search_strategy", "at least one language and database required")
		}
		languageKey, languageValue = "languages", languages
	}
	databases := orArray(in.Databases, []string{"openalex", "semanticscholar", "crossref", "arxiv"})
	if len(databases) == 0 {
		return zero, compiledExtras{}, invalid("search_strategy", "at least one language and database required")
	}
	questions := []object{}
	ids := map[string]bool{}
	projected := map[string]string{}
	for i, q := range in.Questions {
		if strings.TrimSpace(q.Text) == "" || strings.TrimSpace(q.Facet) == "" || strings.TrimSpace(q.Evidence) == "" {
			return zero, compiledExtras{}, invalid("research_questions", "provide text, target facet and evidence type")
		}
		id := fmt.Sprintf("RQ%d", i+1)
		ids[id] = true
		if native {
			if strings.TrimSpace(q.RowID) == "" {
				return zero, compiledExtras{}, invalid("research_questions", "each question requires a stable row_id")
			}
			if _, dup := projected[q.RowID]; dup {
				return zero, compiledExtras{}, invalid("research_questions", "duplicate question row_id "+q.RowID)
			}
			projected[q.RowID] = id
			extras.refs = append(extras.refs, QuestionRef{SourceRowID: q.RowID, CanonicalID: id})
		}
		questions = append(questions, obj("id", id, "text", q.Text, "target_facet", q.Facet, "synthesis_type", with(q.Synthesis, "Comparative Matrix"), "required_evidence_type", q.Evidence))
	}
	makeCriteria := func(list []Criterion, prefix string) ([]object, error) {
		out := []object{}
		for i, c := range list {
			if strings.TrimSpace(c.Text) == "" {
				return nil, invalid("screening_criteria", "criterion text cannot be empty")
			}
			mapped := []string{}
			for _, link := range c.RQs {
				if native {
					pid, known := projected[link]
					if !known {
						return nil, invalid("maps_to_rqs", "unknown research question "+link)
					}
					mapped = append(mapped, pid)
				} else {
					if !ids[link] {
						return nil, invalid("maps_to_rqs", "unknown research question "+link)
					}
					mapped = append(mapped, link)
				}
			}
			out = append(out, obj("id", fmt.Sprintf("%s-%02d", prefix, i+1), "criterion", c.Text, "maps_to_rqs", mapped, "reason_category", c.Reason))
		}
		return out, nil
	}
	includes, e := makeCriteria(in.Includes, "INC")
	if e != nil {
		return zero, compiledExtras{}, e
	}
	excludes, e := makeCriteria(in.Excludes, "EXC")
	if e != nil {
		return zero, compiledExtras{}, e
	}
	concepts := []object{}
	for _, c := range in.Concepts {
		op := with(c.Operator, "OR")
		if strings.TrimSpace(c.Text) == "" || !allowed(op, "AND", "OR") {
			return zero, compiledExtras{}, invalid("core_concepts", "concept must have text and an AND/OR operator")
		}
		concepts = append(concepts, obj("concept", c.Text, "synonyms", array(c.Synonyms), "boolean_operator", op))
		opPtr := op
		extras.concepts = append(extras.concepts, Concept{Text: c.Text, Synonyms: array(c.Synonyms), Operator: &opPtr})
	}
	dimensions := []object{}
	dimIDs := map[string]bool{}
	for _, d := range in.Dimensions {
		typ := with(d.DataType, "free_text")
		if !slug.MatchString(d.ID) || dimIDs[d.ID] || strings.TrimSpace(d.Name) == "" || !allowed(typ, "free_text", "numeric", "categorical", "list") {
			return zero, compiledExtras{}, invalid("matrix_dimensions", "invalid or duplicate extraction column")
		}
		dimIDs[d.ID] = true
		dimensions = append(dimensions, obj("id", d.ID, "name", d.Name, "description", d.Description, "target_section_category", d.Section, "data_type", typ, "required", d.Required, "fallback_value", with(d.Fallback, "Not Reported")))
	}
	protocol := obj("$schema", "schemas/v1/protocol.schema.json", "protocol_id", in.ID, "created_at", in.Timestamp, "project_slug", in.Slug, "playbook_type", in.Playbook,
		"metadata", obj("lead_researcher", in.Lead, "target_venue_type", in.Venue, "timeline_weeks", weeks, "title", in.Title),
		"epistemology", obj("primary_paradigm", with(in.Primary, t.Paradigm), "secondary_paradigm", in.Secondary, "unit_of_analysis", in.Unit, "trustworthiness_framework", with(in.Framework, t.Framework), "epistemological_rationale", in.Rationale, "incompatible_concepts", array(in.Incompatible)),
		"research_questions", questions,
		"search_strategy", obj("core_concepts", concepts, "target_databases", databases, "date_range", obj("end_year", in.End, "start_year", in.Start), languageKey, languageValue, "open_access_preferred", with(in.OpenAccess, true), "target_candidate_pool_size", obj("max", high, "min", low), "golden_seeds", array(in.Seeds)),
		"screening_criteria", obj("inclusion", includes, "exclusion", excludes, "two_tier_screening", with(in.TwoTier, t.TwoTier)),
		"matrix_dimensions", dimensions,
		"verification", obj("retraction_check_required", with(in.Retractions, true), "coi_and_funding_audit_required", with(in.COI, t.COI), "reproducibility_das_cas_check", with(in.Repro, t.Repro), "minimum_trust_score_threshold", pythonFloat(trust)),
		"method", obj("dedup", obj("doi", true, "title_similarity", pythonFloat(0.97), "first_author", true, "year_tolerance", 1), "rules_version", "screening-rules-v1", "not_reported", "unclear", "blinding", "reveal_after_decision", "reporting", t.Reporting))
	raw, e := rawJSON(protocol)
	if e != nil {
		return zero, compiledExtras{}, e
	}
	return Result{raw, fmt.Sprintf("sha256:%x", sha256.Sum256(raw)), t.Version}, extras, nil
}
func resolveLanguageScope(t Template, in Intent) (ResolvedLanguageScope, error) {
	if in.LanguageScope != nil && in.Languages != nil {
		return ResolvedLanguageScope{}, invalid("language_scope", "set either language_scope or languages, not both")
	}
	if in.LanguageScope != nil {
		return validateLanguageScope(*in.LanguageScope, "researcher")
	}
	if in.Languages != nil {
		return validateLanguageScope(LanguageScope{Mode: "restricted", Languages: in.Languages}, "researcher")
	}
	if t.DefaultLanguageScope != nil {
		return validateLanguageScope(*t.DefaultLanguageScope, "template")
	}
	return ResolvedLanguageScope{}, invalid("language_scope", "pinned template defines no language scope")
}

func validateLanguageScope(scope LanguageScope, origin string) (ResolvedLanguageScope, error) {
	switch scope.Mode {
	case "unrestricted":
		if scope.Languages != nil {
			return ResolvedLanguageScope{}, invalid("language_scope", "unrestricted scope must not list languages")
		}
	case "restricted":
		if len(scope.Languages) == 0 {
			return ResolvedLanguageScope{}, invalid("language_scope", "restricted scope requires at least one language")
		}
		seen := map[string]bool{}
		langs := []string{}
		for _, raw := range scope.Languages {
			code, e := normalizeLanguageCode(raw)
			if e != nil {
				return ResolvedLanguageScope{}, invalid("language_scope", "invalid language code "+strconv.Quote(raw))
			}
			if !seen[code] {
				seen[code] = true
				langs = append(langs, code)
			}
		}
		sort.Strings(langs)
		scope.Languages = langs
	default:
		return ResolvedLanguageScope{}, invalid("language_scope", "unknown language mode "+strconv.Quote(scope.Mode))
	}
	resolved := ResolvedLanguageScope{LanguageScope: scope, Origin: origin}
	resolved.Label = languageLabel(scope, origin)
	return resolved, nil
}

func normalizeLanguageCode(raw string) (string, error) {
	code := strings.ReplaceAll(strings.TrimSpace(raw), "_", "-")
	if code == "" || len(code) > 35 {
		return "", fmt.Errorf("empty or overlong language code")
	}
	subtags := strings.Split(code, "-")
	for i, s := range subtags {
		if s == "" {
			return "", fmt.Errorf("empty language subtag")
		}
		if i == 0 {
			if len(s) < 2 || len(s) > 3 || !isAlpha(s) {
				return "", fmt.Errorf("invalid primary language subtag")
			}
			subtags[i] = strings.ToLower(s)
			continue
		}
		switch {
		case len(s) == 4 && isAlpha(s):
			subtags[i] = strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
		case (len(s) == 2 && isAlpha(s)) || (len(s) == 3 && isDigits(s)):
			subtags[i] = strings.ToUpper(s)
		case len(s) >= 5 && len(s) <= 8 && isAlnum(s):
			subtags[i] = strings.ToLower(s)
		default:
			return "", fmt.Errorf("invalid language subtag")
		}
	}
	return strings.Join(subtags, "-"), nil
}

func isAlpha(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return len(s) > 0
}
func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}
func isAlnum(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return len(s) > 0
}

func languageLabel(scope LanguageScope, origin string) string {
	suffix := ""
	if origin == "template" {
		suffix = " · Template default"
	}
	if scope.Mode == "unrestricted" {
		return "No language restriction" + suffix
	}
	if len(scope.Languages) == 1 {
		return languageDisplayName(scope.Languages[0]) + " only" + suffix
	}
	return strings.Join(scope.Languages, ", ") + suffix
}

func languageDisplayName(code string) string {
	switch strings.Split(code, "-")[0] {
	case "en":
		return "English"
	case "fr":
		return "French"
	case "ar":
		return "Arabic"
	case "de":
		return "German"
	case "es":
		return "Spanish"
	case "pt":
		return "Portuguese"
	case "it":
		return "Italian"
	case "nl":
		return "Dutch"
	case "zh":
		return "Chinese"
	case "ja":
		return "Japanese"
	case "ko":
		return "Korean"
	default:
		return strings.ToUpper(strings.Split(code, "-")[0])
	}
}

func languageScopeObject(scope LanguageScope) object {
	if scope.Mode == "restricted" {
		return obj("mode", scope.Mode, "languages", scope.Languages)
	}
	return obj("mode", scope.Mode)
}

// QuerySummary renders the structured plan deterministically: each concept's
// terms joined by its operator (parenthesized when grouped), concepts joined
// by AND. Terms containing whitespace are quoted.
func QuerySummary(concepts []Concept) string {
	parts := []string{}
	for _, c := range concepts {
		op := with(c.Operator, "OR")
		terms := append([]string{c.Text}, c.Synonyms...)
		rendered := make([]string, 0, len(terms))
		for _, term := range terms {
			if strings.ContainsAny(term, " \t") {
				rendered = append(rendered, "\""+term+"\"")
			} else {
				rendered = append(rendered, term)
			}
		}
		group := strings.Join(rendered, " "+op+" ")
		if len(rendered) > 1 {
			group = "(" + group + ")"
		}
		parts = append(parts, group)
	}
	return strings.Join(parts, " AND ")
}

func pythonFloat(x float64) json.Number {
	s := strconv.FormatFloat(x, 'g', -1, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return json.Number(s)
}

type object []any

func obj(kv ...any) object { return kv }
func (o object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i := 0; i < len(o); i += 2 {
		if i != 0 {
			b.WriteByte(',')
		}
		k, e := rawJSON(o[i])
		if e != nil {
			return nil, e
		}
		b.Write(k)
		b.WriteByte(':')
		v, e := rawJSON(o[i+1])
		if e != nil {
			return nil, e
		}
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}
func rawJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if e := enc.Encode(v); e != nil {
		return nil, e
	}
	var out strings.Builder
	for _, r := range strings.TrimSuffix(buf.String(), "\n") {
		switch {
		case r < 127:
			out.WriteRune(r)
		case r <= 0xffff:
			fmt.Fprintf(&out, "\\u%04x", r)
		default:
			a, b := utf16.EncodeRune(r)
			fmt.Fprintf(&out, "\\u%04x\\u%04x", a, b)
		}
	}
	return []byte(out.String()), nil
}
