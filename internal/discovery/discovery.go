// Package discovery owns provider-neutral search planning and execution.
// It has no HTTP, storage or framework imports so review, Inception and
// future modules can share one authority-neutral retrieval path.
package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	PurposeHarvest     = "harvest"
	PurposeExploratory = "exploratory"
	PurposeRecall      = "recall"
)

const (
	RunRunning     = "running"
	RunSucceeded   = "succeeded"
	RunPartial     = "partial"
	RunFailed      = "failed"
	RunCancelled   = "cancelled"
	RunInterrupted = "interrupted"
)

const (
	LegComplete  = "complete"
	LegCapped    = "capped"
	LegFailed    = "failed"
	LegCancelled = "cancelled"
	LegSkipped   = "skipped"
)

const (
	CodeAuth            = "auth_required"
	CodeRateLimited     = "rate_limited"
	CodeTemporary       = "temporary"
	CodeInvalidResponse = "invalid_response"
	CodeBadRequest      = "bad_request"
	CodeNotFound        = "not_found"
	CodeNetwork         = "network"
	CodeProvider        = "provider_error"
)

const (
	GlobalCeiling   = 10_000
	DefaultLimit    = 200
	DefaultPageSize = 100
	MaxPageSize     = 100
	MaxProviders    = 8
	MaxConcepts     = 25
	MaxTerms        = 25
	MaxTermLength   = 500
)

var languageCode = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,8})*$`)

// Invalid is a request-shape refusal. Field names the input the caller can fix.
type Invalid struct{ Field, Message string }

func (e *Invalid) Error() string { return e.Field + ": " + e.Message }

func invalid(field, message string) error { return &Invalid{Field: field, Message: message} }

// Purpose reports whether a purpose is one this package understands.
func ValidPurpose(purpose string) bool {
	switch purpose {
	case PurposeHarvest, PurposeExploratory, PurposeRecall:
		return true
	}
	return false
}

// Concept is one search block. Terms are joined by Operator (OR by default)
// and blocks are joined by AND, matching the compiled protocol's query summary.
type Concept struct {
	Terms    []string `json:"terms"`
	Operator string   `json:"operator,omitempty"`
}

type Query struct {
	Concepts   []Concept `json:"concepts"`
	FromYear   *int      `json:"from_year,omitempty"`
	ToYear     *int      `json:"to_year,omitempty"`
	Languages  []string  `json:"languages,omitempty"`
	OpenAccess bool      `json:"open_access,omitempty"`
}

// Boolean renders the query deterministically. Terms containing whitespace are
// quoted, each concept's terms are joined by its operator and parenthesized
// when grouped, and concepts are joined by AND.
func (q Query) Boolean() string {
	parts := make([]string, 0, len(q.Concepts))
	for _, concept := range q.Concepts {
		op := "OR"
		if strings.EqualFold(strings.TrimSpace(concept.Operator), "AND") {
			op = "AND"
		}
		rendered := make([]string, 0, len(concept.Terms))
		for _, term := range concept.Terms {
			term = strings.TrimSpace(term)
			if strings.ContainsAny(term, " \t") {
				rendered = append(rendered, `"`+term+`"`)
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

func (q Query) Validate() error {
	if len(q.Concepts) == 0 {
		return invalid("query.concepts", "provide at least one concept")
	}
	if len(q.Concepts) > MaxConcepts {
		return invalid("query.concepts", fmt.Sprintf("use at most %d concepts", MaxConcepts))
	}
	for i, concept := range q.Concepts {
		if len(concept.Terms) == 0 {
			return invalid(fmt.Sprintf("query.concepts[%d].terms", i), "provide at least one term")
		}
		if len(concept.Terms) > MaxTerms {
			return invalid(fmt.Sprintf("query.concepts[%d].terms", i), fmt.Sprintf("use at most %d terms", MaxTerms))
		}
		for j, term := range concept.Terms {
			term = strings.TrimSpace(term)
			switch {
			case term == "" || !utf8.ValidString(term):
				return invalid(fmt.Sprintf("query.concepts[%d].terms[%d]", i, j), "terms must be nonempty UTF-8 text")
			case utf8.RuneCountInString(term) > MaxTermLength:
				return invalid(fmt.Sprintf("query.concepts[%d].terms[%d]", i, j), fmt.Sprintf("terms must be at most %d characters", MaxTermLength))
			case strings.ContainsAny(term, "\r\n\t"):
				return invalid(fmt.Sprintf("query.concepts[%d].terms[%d]", i, j), "remove control characters from search terms")
			}
		}
		switch strings.ToUpper(strings.TrimSpace(concept.Operator)) {
		case "", "AND", "OR":
		default:
			return invalid(fmt.Sprintf("query.concepts[%d].operator", i), "use AND or OR")
		}
	}
	if q.FromYear != nil && (*q.FromYear < 1800 || *q.FromYear > 2100) {
		return invalid("query.from_year", "must be between 1800 and 2100")
	}
	if q.ToYear != nil && (*q.ToYear < 1800 || *q.ToYear > 2100) {
		return invalid("query.to_year", "must be between 1800 and 2100")
	}
	if q.FromYear != nil && q.ToYear != nil && *q.FromYear > *q.ToYear {
		return invalid("query.from_year", "must not be after to_year")
	}
	for i, language := range q.Languages {
		if !languageCode.MatchString(strings.ToLower(strings.TrimSpace(language))) {
			return invalid(fmt.Sprintf("query.languages[%d]", i), "use an ISO 639 language code")
		}
	}
	return nil
}

// Normalize lowercases language codes, uppercases operators and drops duplicate
// languages without reordering terms.
func (q Query) Normalize() Query {
	out := q
	out.Languages = nil
	seen := map[string]bool{}
	for _, language := range q.Languages {
		code := strings.ToLower(strings.TrimSpace(language))
		if code != "" && !seen[code] {
			seen[code] = true
			out.Languages = append(out.Languages, code)
		}
	}
	out.Concepts = make([]Concept, len(q.Concepts))
	for i, concept := range q.Concepts {
		operator := strings.ToUpper(strings.TrimSpace(concept.Operator))
		if operator != "AND" {
			operator = "OR"
		}
		out.Concepts[i] = Concept{Terms: append([]string(nil), concept.Terms...), Operator: operator}
	}
	return out
}

// Sanitized removes punctuation that providers use as filter or grouping
// syntax. Derived protocols are always plannable; adapters that must alter
// terms disclose it in their translation notes.
func (q Query) Sanitized() (Query, int) {
	out := q
	out.Concepts = make([]Concept, len(q.Concepts))
	changed := 0
	for i, concept := range q.Concepts {
		terms := make([]string, len(concept.Terms))
		for j, term := range concept.Terms {
			cleaned := SanitizeTerm(term)
			if cleaned != strings.TrimSpace(term) {
				changed++
			}
			terms[j] = cleaned
		}
		out.Concepts[i] = Concept{Terms: terms, Operator: concept.Operator}
	}
	return out, changed
}

// SanitizeTerm removes the characters provider APIs use as syntax separators.
func SanitizeTerm(term string) string {
	var b strings.Builder
	for _, r := range term {
		switch r {
		case ',', '|', '"', '(', ')', ':':
			b.WriteRune(' ')
		default:
			if r < 0x20 || r == 0x7f {
				b.WriteRune(' ')
				continue
			}
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Param list entries (rather than a map) keep translated queries deterministic
// when they are serialized, hashed and replayed.
type Param struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type TranslatedQuery struct {
	Provider  string   `json:"provider"`
	Query     string   `json:"query"`
	Params    []Param  `json:"params"`
	Applied   []string `json:"applied"`
	Unapplied []string `json:"unapplied,omitempty"`
	Notes     []string `json:"notes,omitempty"`
}

type Cursor struct {
	Token  string `json:"token,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

type Record struct {
	Provider    string   `json:"provider"`
	ProviderID  string   `json:"provider_id"`
	Title       string   `json:"title"`
	DOI         string   `json:"doi,omitempty"`
	Year        *int     `json:"year,omitempty"`
	Authors     []string `json:"authors"`
	Abstract    string   `json:"abstract,omitempty"`
	Venue       string   `json:"venue,omitempty"`
	Type        string   `json:"type,omitempty"`
	OpenAccess  bool     `json:"open_access"`
	URL         string   `json:"url,omitempty"`
	Duplicate   bool     `json:"duplicate,omitempty"`
	DuplicateOf string   `json:"duplicate_of,omitempty"`
}

type Batch struct {
	Records  []Record `json:"records"`
	Next     Cursor   `json:"next"`
	HasMore  bool     `json:"has_more"`
	Total    *int     `json:"total,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

type Identifier struct {
	DOI        string `json:"doi,omitempty"`
	ProviderID string `json:"provider_id,omitempty"`
}

type Capabilities struct {
	Search           bool `json:"search"`
	BooleanOperators bool `json:"boolean_operators"`
	FieldedSearch    bool `json:"fielded_search"`
	YearRange        bool `json:"year_range"`
	LanguageFilter   bool `json:"language_filter"`
	OpenAccessFilter bool `json:"open_access_filter"`
	CursorPaging     bool `json:"cursor_paging"`
	ResolveByDOI     bool `json:"resolve_by_doi"`
	References       bool `json:"references"`
	Citations        bool `json:"citations"`
	MaxPageSize      int  `json:"max_page_size"`
	MaxRecords       int  `json:"max_records"`
}

type Descriptor struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Version        string `json:"version"`
	Available      bool   `json:"available"`
	DisabledReason string `json:"disabled_reason,omitempty"`
	// OptIn providers stay registered and explicitly selectable but are left
	// out of the implicit plan when a request names no providers.
	OptIn        bool         `json:"opt_in,omitempty"`
	Purposes     []string     `json:"purposes"`
	Credential   string       `json:"credential"`
	Capabilities Capabilities `json:"capabilities"`
}

// Provider is one replaceable search adapter. Translate must be pure and must
// return exactly the filters Fetch will send, so a stored plan replays the
// executed request rather than a description of it.
type Provider interface {
	Describe() Descriptor
	Translate(Query) (TranslatedQuery, error)
	Fetch(context.Context, TranslatedQuery, Cursor, int) (Batch, error)
}

// Resolver is the optional known-item capability. Adapters that cannot answer
// identifier lookups simply do not implement it.
type Resolver interface {
	Resolve(context.Context, Identifier) (Record, error)
}

type ProviderError struct {
	Provider  string `json:"provider"`
	Code      string `json:"code"`
	Status    int    `json:"status,omitempty"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable,omitempty"`
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("%s: %s (%s)", e.Provider, e.Message, e.Code)
}

// AsProviderError normalizes adapter and transport errors for durable legs.
// Messages are bounded and single-line so raw response bodies and credentials
// never reach storage or the UI.
func AsProviderError(provider string, err error) *ProviderError {
	var failure *ProviderError
	if errors.As(err, &failure) {
		copied := *failure
		if copied.Provider == "" {
			copied.Provider = provider
		}
		copied.Message = cleanMessage(copied.Message)
		return &copied
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &ProviderError{Provider: provider, Code: CodeNetwork, Message: "the request was cancelled"}
	}
	return &ProviderError{Provider: provider, Code: CodeProvider, Message: cleanMessage(err.Error())}
}

func cleanMessage(message string) string {
	message = strings.Join(strings.Fields(message), " ")
	if message == "" {
		return "provider request failed"
	}
	if utf8.RuneCountInString(message) > 300 {
		runes := []rune(message)
		message = string(runes[:300])
	}
	return message
}

func NormalizeDOI(raw string) string {
	doi := strings.ToLower(strings.TrimSpace(raw))
	for _, prefix := range []string{"https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/", "doi:"} {
		doi = strings.TrimPrefix(doi, prefix)
	}
	return strings.TrimSpace(doi)
}

// TitleKey folds a title for duplicate evidence without changing the record.
// Letters and digits from every script are kept; an all-punctuation title has
// no stable key.
func TitleKey(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Key identifies a record for run-local duplicate annotation. DOI wins over a
// title/year fold; neither replaces the source record or its lineage.
func (r Record) Key() string {
	if doi := NormalizeDOI(r.DOI); doi != "" {
		return "doi:" + doi
	}
	title := TitleKey(r.Title)
	if title == "" {
		return ""
	}
	year := ""
	if r.Year != nil {
		year = fmt.Sprintf("%d", *r.Year)
	}
	return "title:" + title + "|" + year
}

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
