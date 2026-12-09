package inception

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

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
}

func Templates() []Template {
	return []Template{
		{"PRISMA_SLR", 1, "Systematic literature review", "Answer a focused question with a reproducible search and explicit eligibility.", "prisma-2020", "Positivist", "PRISMA 2020", 12, 500, 2000, true, true, true, 6},
		{"SCOPING_REVIEW", 1, "Scoping review", "Map the evidence, concepts and gaps across a broader topic.", "prisma-scr", "Pragmatist / Mixed Methods", "JBI Scoping Review Framework", 6, 200, 1000, true, true, true, 5},
		{"RAPID_EVIDENCE", 1, "Rapid evidence review", "Answer a focused question quickly. State what was narrowed or omitted and why.", "prisma-2020", "Positivist", "REA Guidelines", 2, 50, 200, false, false, false, 5},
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

type Question struct {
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
	ID           string      `json:"protocol_id"`
	Timestamp    string      `json:"genesis_timestamp"`
	Slug         string      `json:"project_slug"`
	Playbook     string      `json:"playbook_type"`
	Title        string      `json:"title"`
	Lead         string      `json:"lead_researcher"`
	Venue        string      `json:"target_venue_type"`
	Weeks        *int        `json:"timeline_weeks"`
	Primary      *string     `json:"primary_paradigm"`
	Secondary    *string     `json:"secondary_paradigm"`
	Unit         string      `json:"unit_of_analysis"`
	Framework    *string     `json:"trustworthiness_framework"`
	Rationale    string      `json:"epistemological_rationale"`
	Incompatible []string    `json:"incompatible_concepts"`
	Questions    []Question  `json:"research_questions"`
	Concepts     []Concept   `json:"core_concepts"`
	Databases    []string    `json:"target_databases"`
	Start        *int        `json:"start_year"`
	End          *int        `json:"end_year"`
	Languages    []string    `json:"languages"`
	OpenAccess   *bool       `json:"open_access_preferred"`
	PoolMin      *int        `json:"pool_min"`
	PoolMax      *int        `json:"pool_max"`
	Seeds        []string    `json:"golden_seeds"`
	Includes     []Criterion `json:"inclusion_criteria"`
	Excludes     []Criterion `json:"exclusion_criteria"`
	TwoTier      *bool       `json:"two_tier_screening"`
	Dimensions   []Dimension `json:"matrix_dimensions"`
	Retractions  *bool       `json:"retraction_check_required"`
	COI          *bool       `json:"coi_and_funding_audit_required"`
	Repro        *bool       `json:"reproducibility_das_cas_check"`
	Trust        *float64    `json:"minimum_trust_score_threshold"`
}
type Result struct {
	Protocol        json.RawMessage `json:"protocol"`
	Fingerprint     string          `json:"protocol_fingerprint"`
	TemplateVersion int             `json:"template_version"`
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
func Compile(in Intent) (Result, error) {
	var zero Result
	t, ok := template(in.Playbook)
	if !ok {
		return zero, invalid("playbook_type", "choose a supported review template")
	}
	if strings.TrimSpace(in.ID) == "" || !slug.MatchString(in.Slug) {
		return zero, invalid("identity", "protocol ID and valid project slug are required")
	}
	timestamp, e := time.Parse(time.RFC3339Nano, in.Timestamp)
	if e != nil {
		return zero, invalid("genesis_timestamp", "expected a pinned RFC3339 UTC timestamp")
	}
	_, offset := timestamp.Zone()
	if offset != 0 {
		return zero, invalid("genesis_timestamp", "must be UTC")
	}
	if strings.TrimSpace(in.Unit) == "" || strings.TrimSpace(in.Rationale) == "" {
		return zero, invalid("epistemology", "unit of analysis and rationale are required")
	}
	paradigms := []string{"Positivist", "Interpretivist", "Design Science", "Pragmatist / Mixed Methods"}
	if !allowed(with(in.Primary, t.Paradigm), paradigms...) || (in.Secondary != nil && !allowed(*in.Secondary, paradigms...)) {
		return zero, invalid("primary_paradigm", "unsupported paradigm")
	}
	if len(in.Questions) == 0 || len(in.Concepts) == 0 || len(in.Includes) == 0 || len(in.Excludes) == 0 {
		return zero, invalid("intent", "research questions, concepts, inclusion and exclusion criteria are required")
	}
	if in.Start != nil && in.End != nil && *in.Start > *in.End {
		return zero, invalid("date_range", "start year exceeds end year")
	}
	low, high := with(in.PoolMin, t.PoolMin), with(in.PoolMax, t.PoolMax)
	if low < 0 || high < low {
		return zero, invalid("target_candidate_pool_size", "invalid pool range")
	}
	trust := with(in.Trust, t.Trust)
	if math.IsNaN(trust) || math.IsInf(trust, 0) || trust < 0 || trust > 10 {
		return zero, invalid("minimum_trust_score_threshold", "must be between 0 and 10")
	}
	weeks := with(in.Weeks, t.Weeks)
	if weeks < 1 {
		return zero, invalid("timeline_weeks", "must be positive")
	}
	languages := orArray(in.Languages, []string{"en"})
	databases := orArray(in.Databases, []string{"openalex", "semanticscholar", "crossref", "arxiv"})
	if len(languages) == 0 || len(databases) == 0 {
		return zero, invalid("search_strategy", "at least one language and database required")
	}
	questions := []object{}
	ids := map[string]bool{}
	for i, q := range in.Questions {
		if strings.TrimSpace(q.Text) == "" || strings.TrimSpace(q.Facet) == "" || strings.TrimSpace(q.Evidence) == "" {
			return zero, invalid("research_questions", "provide text, target facet and evidence type")
		}
		id := fmt.Sprintf("RQ%d", i+1)
		ids[id] = true
		questions = append(questions, obj("id", id, "text", q.Text, "target_facet", q.Facet, "synthesis_type", with(q.Synthesis, "Comparative Matrix"), "required_evidence_type", q.Evidence))
	}
	makeCriteria := func(list []Criterion, prefix string) ([]object, error) {
		out := []object{}
		for i, c := range list {
			if strings.TrimSpace(c.Text) == "" {
				return nil, invalid("screening_criteria", "criterion text cannot be empty")
			}
			for _, id := range c.RQs {
				if !ids[id] {
					return nil, invalid("maps_to_rqs", "unknown research question "+id)
				}
			}
			out = append(out, obj("id", fmt.Sprintf("%s-%02d", prefix, i+1), "criterion", c.Text, "maps_to_rqs", array(c.RQs), "reason_category", c.Reason))
		}
		return out, nil
	}
	includes, e := makeCriteria(in.Includes, "INC")
	if e != nil {
		return zero, e
	}
	excludes, e := makeCriteria(in.Excludes, "EXC")
	if e != nil {
		return zero, e
	}
	concepts := []object{}
	for _, c := range in.Concepts {
		op := with(c.Operator, "OR")
		if strings.TrimSpace(c.Text) == "" || !allowed(op, "AND", "OR") {
			return zero, invalid("core_concepts", "concept must have text and an AND/OR operator")
		}
		concepts = append(concepts, obj("concept", c.Text, "synonyms", array(c.Synonyms), "boolean_operator", op))
	}
	dimensions := []object{}
	dimIDs := map[string]bool{}
	for _, d := range in.Dimensions {
		typ := with(d.DataType, "free_text")
		if !slug.MatchString(d.ID) || dimIDs[d.ID] || strings.TrimSpace(d.Name) == "" || !allowed(typ, "free_text", "numeric", "categorical", "list") {
			return zero, invalid("matrix_dimensions", "invalid or duplicate extraction column")
		}
		dimIDs[d.ID] = true
		dimensions = append(dimensions, obj("id", d.ID, "name", d.Name, "description", d.Description, "target_section_category", d.Section, "data_type", typ, "required", d.Required, "fallback_value", with(d.Fallback, "Not Reported")))
	}
	protocol := obj("$schema", "schemas/v1/protocol.schema.json", "protocol_id", in.ID, "created_at", in.Timestamp, "project_slug", in.Slug, "playbook_type", in.Playbook,
		"metadata", obj("lead_researcher", in.Lead, "target_venue_type", in.Venue, "timeline_weeks", weeks, "title", in.Title),
		"epistemology", obj("primary_paradigm", with(in.Primary, t.Paradigm), "secondary_paradigm", in.Secondary, "unit_of_analysis", in.Unit, "trustworthiness_framework", with(in.Framework, t.Framework), "epistemological_rationale", in.Rationale, "incompatible_concepts", array(in.Incompatible)),
		"research_questions", questions,
		"search_strategy", obj("core_concepts", concepts, "target_databases", databases, "date_range", obj("end_year", in.End, "start_year", in.Start), "languages", languages, "open_access_preferred", with(in.OpenAccess, true), "target_candidate_pool_size", obj("max", high, "min", low), "golden_seeds", array(in.Seeds)),
		"screening_criteria", obj("inclusion", includes, "exclusion", excludes, "two_tier_screening", with(in.TwoTier, t.TwoTier)),
		"matrix_dimensions", dimensions,
		"verification", obj("retraction_check_required", with(in.Retractions, true), "coi_and_funding_audit_required", with(in.COI, t.COI), "reproducibility_das_cas_check", with(in.Repro, t.Repro), "minimum_trust_score_threshold", pythonFloat(trust)),
		"method", obj("dedup", obj("doi", true, "title_similarity", pythonFloat(0.97), "first_author", true, "year_tolerance", 1), "rules_version", "screening-rules-v1", "not_reported", "unclear", "blinding", "reveal_after_decision", "reporting", t.Reporting))
	raw, e := rawJSON(protocol)
	if e != nil {
		return zero, e
	}
	return Result{raw, fmt.Sprintf("sha256:%x", sha256.Sum256(raw)), t.Version}, nil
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
