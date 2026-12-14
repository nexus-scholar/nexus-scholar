package discovery

import (
	"context"
	"fmt"
	"strings"
)

// Citation directions for graph walks. Backward reads the works a seed
// references; forward reads the works that cite the seed.
const (
	DirectionBackward = "backward"
	DirectionForward  = "forward"
)

// ValidDirection reports whether direction is one this package understands.
func ValidDirection(direction string) bool {
	return direction == DirectionBackward || direction == DirectionForward
}

// SupportsCitation reports whether the declared capabilities cover a
// direction. Search and citation purposes are checked separately: a provider
// may search without being able to chase citations.
func (c Capabilities) SupportsCitation(direction string) bool {
	switch direction {
	case DirectionBackward:
		return c.References
	case DirectionForward:
		return c.Citations
	}
	return false
}

// CitationRequest is one seed/provider/direction unit of a citation chase.
// FromYear and ToYear are the requested publication window; an adapter that
// cannot express them as provider filters applies them locally and discloses
// that in the batch warnings instead of reporting a provider filter.
type CitationRequest struct {
	Seed      Identifier `json:"seed"`
	Direction string     `json:"direction"`
	FromYear  *int       `json:"from_year,omitempty"`
	ToYear    *int       `json:"to_year,omitempty"`
}

func (r CitationRequest) Validate() error {
	if !ValidDirection(r.Direction) {
		return invalid("direction", "use backward or forward")
	}
	if strings.TrimSpace(r.Seed.DOI) == "" && strings.TrimSpace(r.Seed.ProviderID) == "" {
		return invalid("seed", "provide a DOI or provider identifier")
	}
	if r.FromYear != nil && (*r.FromYear < 1800 || *r.FromYear > 2100) {
		return invalid("from_year", "must be between 1800 and 2100")
	}
	if r.ToYear != nil && (*r.ToYear < 1800 || *r.ToYear > 2100) {
		return invalid("to_year", "must be between 1800 and 2100")
	}
	if r.FromYear != nil && r.ToYear != nil && *r.FromYear > *r.ToYear {
		return invalid("from_year", "must not be after to_year")
	}
	return nil
}

// CitationEndpoint is one normalized node of a citation edge. ProviderID is
// the adapter's canonical identifier (a bare OpenAlex ID rather than its URL
// form, a Semantic Scholar paper ID rather than a landing-page URL) and DOI is
// filled only when the provider reported one.
type CitationEndpoint struct {
	Provider   string `json:"provider"`
	ProviderID string `json:"provider_id"`
	DOI        string `json:"doi,omitempty"`
}

// Endpoint returns the normalized citation endpoint for a record.
func (r Record) Endpoint() CitationEndpoint {
	return CitationEndpoint{
		Provider:   strings.TrimSpace(r.Provider),
		ProviderID: strings.TrimSpace(r.ProviderID),
		DOI:        NormalizeDOI(r.DOI),
	}
}

// CitationEdge is one ordered discovery edge. From is always the seed endpoint
// and To is the endpoint reached by the requested direction, so both backward
// and forward reads extend the graph from the same origin. Direction states
// whether To references From (backward) or cites From (forward).
type CitationEdge struct {
	From CitationEndpoint `json:"from"`
	To   CitationEndpoint `json:"to"`
}

// CitationBatch is one bounded page of a citation read. Bounded reports that a
// provider or caller bound applied; Capped reports that coverage cannot be
// credited as complete because of such a bound. A bounded read is never
// complete, even when the page happens to be the last one.
type CitationBatch struct {
	Provider  string         `json:"provider"`
	Direction string         `json:"direction"`
	Seed      Identifier     `json:"seed"`
	Records   []Record       `json:"records"`
	Edges     []CitationEdge `json:"edges"`
	Next      Cursor         `json:"next"`
	HasMore   bool           `json:"has_more"`
	Total     *int           `json:"total,omitempty"`
	Bounded   bool           `json:"bounded"`
	Capped    bool           `json:"capped"`
	Warnings  []string       `json:"warnings,omitempty"`
}

// Warn appends a single-line warning once, ignoring blanks.
func (b *CitationBatch) Warn(note string) {
	b.Warnings = appendNote(b.Warnings, note)
}

// CitationProvider is the optional citation-chasing capability. An adapter
// implements it when it can read at least one direction and declares the ones
// it supports in Capabilities.References and Capabilities.Citations. Callers
// check the capability for the requested direction; a provider that cannot
// chase is skipped, never recorded as a failed leg.
type CitationProvider interface {
	CitationPage(context.Context, CitationRequest, Cursor, int) (CitationBatch, error)
}

// CitationSupport returns the citation adapter for a provider and direction.
// The bool is false when the provider has no adapter or has not declared that
// direction; that is a skip, not an error.
func CitationSupport(provider Provider, direction string) (CitationProvider, bool) {
	if provider == nil || !ValidDirection(direction) {
		return nil, false
	}
	if !provider.Describe().Capabilities.SupportsCitation(direction) {
		return nil, false
	}
	adapter, ok := provider.(CitationProvider)
	return adapter, ok
}

// CitationLeg is the planned state of one provider/direction read for a seed.
// Skipped legs carry the reason they will not run; they are not failures.
type CitationLeg struct {
	Provider   string     `json:"provider"`
	Direction  string     `json:"direction"`
	Seed       Identifier `json:"seed"`
	Skipped    bool       `json:"skipped,omitempty"`
	SkipReason string     `json:"skip_reason,omitempty"`
}

// PlanCitations checks each provider's citation capability for the requested
// direction without touching the network. Providers that cannot chase are
// skipped with a note instead of failing the plan.
func (e *Engine) PlanCitations(request CitationRequest, providers []string) ([]CitationLeg, error) {
	if err := request.Validate(); err != nil {
		return nil, err
	}
	if e == nil || e.Registry == nil || len(e.Registry.Keys()) == 0 {
		return nil, invalid("providers", "no search providers are configured")
	}
	keys := providers
	if len(keys) == 0 {
		keys = e.Registry.DefaultKeys()
	}
	if len(keys) == 0 {
		return nil, invalid("providers", "provide at least one provider")
	}
	if len(keys) > MaxProviders {
		return nil, invalid("providers", fmt.Sprintf("use at most %d providers", MaxProviders))
	}
	seen := map[string]bool{}
	legs := make([]CitationLeg, 0, len(keys))
	for _, key := range keys {
		if key == "" || seen[key] {
			return nil, invalid("providers", "provider keys must be nonempty and unique")
		}
		seen[key] = true
		provider, ok := e.Registry.Provider(key)
		if !ok {
			return nil, invalid("providers", "unknown provider "+key)
		}
		leg := CitationLeg{Provider: key, Direction: request.Direction, Seed: request.Seed}
		descriptor := provider.Describe()
		switch {
		case !descriptor.Available:
			leg.Skipped = true
			leg.SkipReason = descriptor.DisabledReason
			if leg.SkipReason == "" {
				leg.SkipReason = "provider is not available"
			}
		case !descriptor.Capabilities.SupportsCitation(request.Direction):
			leg.Skipped = true
			leg.SkipReason = "provider does not support " + request.Direction + " citation chasing"
		default:
			if _, ok := provider.(CitationProvider); !ok {
				leg.Skipped = true
				leg.SkipReason = "provider does not implement citation reads"
			}
		}
		legs = append(legs, leg)
	}
	return legs, nil
}
