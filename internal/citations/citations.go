// Package citations runs provider-neutral citation chases over the discovery
// engine: backward and forward reads per seed/provider/direction, bounded by
// caller caps, merged into one deduplicated candidate and edge set. It owns no
// storage or HTTP; the adapters registered with discovery perform the I/O.
package citations

import (
	"context"
	"fmt"
	"strings"

	"app/internal/discovery"
)

// Leg statuses. Complete, capped, failed and skipped follow discovery's leg
// vocabulary; partial adds "some records were read before the leg failed".
const (
	LegComplete = discovery.LegComplete
	LegPartial  = "partial"
	LegCapped   = discovery.LegCapped
	LegFailed   = discovery.LegFailed
	LegSkipped  = discovery.LegSkipped
)

// Cap sources explain why a capped leg cannot be credited as complete.
const (
	// CapProviderBound means the provider itself reported a bound.
	CapProviderBound = "provider_bound"
	// CapPerLeg means Options.PerLegCap stopped the leg.
	CapPerLeg = "per_leg_cap"
	// CapGlobal means Options.GlobalCap stopped the leg.
	CapGlobal = "global_cap"
	// CapPageBudget means paging made no progress (a repeated cursor or an
	// empty page that still claimed more), so coverage was not credited.
	CapPageBudget = "page_budget"
)

// Aggregate result statuses.
const (
	StatusSucceeded = discovery.RunSucceeded
	StatusPartial   = discovery.RunPartial
	StatusFailed    = discovery.RunFailed
	StatusSkipped   = "skipped"
	StatusCancelled = discovery.RunCancelled
)

// Options configures one chase. Empty Providers uses the registry's default
// providers and empty Directions runs both backward and forward. Zero caps mean
// no caller cap; a provider bound still prevents a leg from being complete.
// FromYear and ToYear are passed through as the requested publication window.
type Options struct {
	Seeds      []discovery.Identifier
	Providers  []string
	Directions []string
	FromYear   *int
	ToYear     *int
	PerLegCap  int
	GlobalCap  int
	PageSize   int
}

// settings is Options after defaults and validation.
type settings struct {
	seeds      []discovery.Identifier
	providers  []string
	directions []string
	fromYear   *int
	toYear     *int
	perLegCap  int
	globalCap  int
	pageSize   int
}

// LegRef identifies the seed/provider/direction leg that reached a candidate
// or produced an edge.
type LegRef struct {
	Provider  string               `json:"provider"`
	Direction string               `json:"direction"`
	Seed      discovery.Identifier `json:"seed"`
}

// Candidate is one staged record with the legs that reached it. Later
// occurrences of the same identity are folded into the first candidate rather
// than staged again, so Merged counts the provenance that was absorbed.
type Candidate struct {
	Record discovery.Record `json:"record"`
	Legs   []LegRef         `json:"legs"`
	Merged int              `json:"merged,omitempty"`
}

// Identity is the stable merge identity of the candidate's record: the key the
// merger deduplicates on and the key persisted candidates are unique by inside
// one run.
func (c Candidate) Identity() string { return candidateKey(c.Record) }

// Edge is one normalized citation edge and the leg that produced it.
type Edge struct {
	discovery.CitationEdge
	Leg LegRef `json:"leg"`
}

// LegResult is the outcome of one seed/provider/direction read. Fetched counts
// accepted records, not pages. Bounded reports that the provider applied a
// bound; Capped reports that coverage cannot be credited as complete and
// CapSource says what stopped it.
type LegResult struct {
	Provider      string                   `json:"provider"`
	Direction     string                   `json:"direction"`
	Seed          discovery.Identifier     `json:"seed"`
	FromYear      *int                     `json:"from_year,omitempty"`
	ToYear        *int                     `json:"to_year,omitempty"`
	Status        string                   `json:"status"`
	SkipReason    string                   `json:"skip_reason,omitempty"`
	FailureReason string                   `json:"failure_reason,omitempty"`
	Error         *discovery.ProviderError `json:"error,omitempty"`
	Cap           int                      `json:"cap,omitempty"`
	CapSource     string                   `json:"cap_source,omitempty"`
	Fetched       int                      `json:"fetched"`
	ReportedTotal *int                     `json:"reported_total,omitempty"`
	Bounded       bool                     `json:"bounded"`
	Capped        bool                     `json:"capped"`
	Warnings      []string                 `json:"warnings,omitempty"`

	records   []discovery.Record
	edges     []Edge
	cancelled bool
}

// Result is one deterministic chase output: every leg's receipt, the staged
// candidates and the ordered citation graph. Excluded counts provider records
// that matched a seed and were therefore never staged.
type Result struct {
	Status     string      `json:"status"`
	Legs       []LegResult `json:"legs"`
	Candidates []Candidate `json:"candidates"`
	Edges      []Edge      `json:"edges"`
	Excluded   int         `json:"excluded,omitempty"`
	Warnings   []string    `json:"warnings,omitempty"`
	Error      string      `json:"error,omitempty"`
}

// Run executes every seed x provider x direction leg in that order. Skipped
// legs never fail a chase, a failed leg never stops the remaining legs, and a
// cancelled context returns the partial result with ctx.Err(). Provider
// failures are recorded on their legs, never returned as an error.
func Run(ctx context.Context, engine *discovery.Engine, options Options) (Result, error) {
	result := Result{
		Legs:       []LegResult{},
		Candidates: []Candidate{},
		Edges:      []Edge{},
		Warnings:   []string{},
	}
	resolved, err := options.resolve(engine)
	if err != nil {
		result.Status = StatusFailed
		result.Error = err.Error()
		return result, err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	merge := newMerger(resolved.seeds, resolved.providers)
	fetched := 0
	globalNoted := false
	for _, seed := range resolved.seeds {
		for _, providerKey := range resolved.providers {
			provider, _ := engine.Registry.Provider(providerKey)
			for _, direction := range resolved.directions {
				if err := ctx.Err(); err != nil {
					return cancelled(result, merge, err)
				}
				remaining := -1
				if resolved.globalCap > 0 {
					remaining = resolved.globalCap - fetched
					if remaining < 0 {
						remaining = 0
					}
				}
				leg := runLeg(ctx, provider, providerKey, direction, seed, resolved, remaining)
				if leg.CapSource == CapGlobal && !globalNoted {
					result.Warnings = appendNote(result.Warnings, fmt.Sprintf("global citation cap reached at %d records", resolved.globalCap))
					globalNoted = true
				}
				excluded := 0
				reference := LegRef{Provider: providerKey, Direction: direction, Seed: seed}
				for _, record := range leg.records {
					if merge.matchesSeed(record) {
						excluded++
						continue
					}
					merge.addRecord(record, reference)
				}
				if excluded > 0 {
					leg.Warnings = appendNote(leg.Warnings, fmt.Sprintf("excluded %d record(s) that matched chase seeds", excluded))
					result.Excluded += excluded
				}
				for _, edge := range leg.edges {
					merge.addEdge(edge)
				}
				for _, warning := range leg.Warnings {
					result.Warnings = appendNote(result.Warnings, warning)
				}
				result.Legs = append(result.Legs, leg)
				fetched += leg.Fetched
				if leg.cancelled {
					return cancelled(result, merge, ctx.Err())
				}
			}
		}
	}
	result.Candidates, result.Edges = merge.finish()
	result.Status, result.Error = aggregate(result.Legs)
	return result, nil
}

func cancelled(result Result, merge *merger, err error) (Result, error) {
	if err == nil {
		err = context.Canceled
	}
	result.Candidates, result.Edges = merge.finish()
	result.Status = StatusCancelled
	result.Error = err.Error()
	return result, err
}

func aggregate(legs []LegResult) (string, string) {
	if len(legs) == 0 {
		return StatusFailed, "no citation legs were planned"
	}
	ran, failed, incomplete, skipped := 0, 0, 0, 0
	for _, leg := range legs {
		if leg.Status == LegSkipped {
			skipped++
			continue
		}
		ran++
		switch leg.Status {
		case LegFailed:
			failed++
		case LegCapped, LegPartial:
			incomplete++
		}
	}
	switch {
	case ran == 0:
		return StatusSkipped, ""
	case failed == ran:
		return StatusFailed, "all citation legs failed"
	case failed > 0 || incomplete > 0 || skipped > 0:
		return StatusPartial, ""
	default:
		return StatusSucceeded, ""
	}
}

func (o Options) resolve(engine *discovery.Engine) (settings, error) {
	if engine == nil || engine.Registry == nil {
		return settings{}, fmt.Errorf("providers: no discovery engine is configured")
	}
	seeds, err := normalizeSeeds(o.Seeds)
	if err != nil {
		return settings{}, err
	}
	providers := append([]string(nil), o.Providers...)
	if len(providers) == 0 {
		providers = engine.Registry.DefaultKeys()
	}
	if len(providers) == 0 {
		return settings{}, fmt.Errorf("providers: no search providers are configured")
	}
	if len(providers) > discovery.MaxProviders {
		return settings{}, fmt.Errorf("providers: use at most %d providers", discovery.MaxProviders)
	}
	seen := map[string]bool{}
	for _, key := range providers {
		if key == "" || seen[key] {
			return settings{}, fmt.Errorf("providers: provider keys must be nonempty and unique")
		}
		seen[key] = true
		if _, ok := engine.Registry.Provider(key); !ok {
			return settings{}, fmt.Errorf("providers: unknown provider %s", key)
		}
	}
	directions := append([]string(nil), o.Directions...)
	if len(directions) == 0 {
		directions = []string{discovery.DirectionBackward, discovery.DirectionForward}
	}
	seenDirections := map[string]bool{}
	for _, direction := range directions {
		if !discovery.ValidDirection(direction) {
			return settings{}, fmt.Errorf("directions: %q is not backward or forward", direction)
		}
		if seenDirections[direction] {
			return settings{}, fmt.Errorf("directions: directions must be unique")
		}
		seenDirections[direction] = true
	}
	if o.PerLegCap < 0 {
		return settings{}, fmt.Errorf("per_leg_cap: must not be negative")
	}
	if o.GlobalCap < 0 {
		return settings{}, fmt.Errorf("global_cap: must not be negative")
	}
	if o.PageSize < 0 {
		return settings{}, fmt.Errorf("page_size: must not be negative")
	}
	if err := validateWindow(o.FromYear, o.ToYear); err != nil {
		return settings{}, err
	}
	pageSize := o.PageSize
	if pageSize == 0 {
		pageSize = discovery.DefaultPageSize
	}
	return settings{
		seeds: seeds, providers: providers, directions: directions,
		fromYear: o.FromYear, toYear: o.ToYear,
		perLegCap: o.PerLegCap, globalCap: o.GlobalCap, pageSize: pageSize,
	}, nil
}

// normalizeSeeds trims identifiers, drops exact repeats DOI-first and keeps the
// first occurrence's order.
func normalizeSeeds(input []discovery.Identifier) ([]discovery.Identifier, error) {
	seeds := make([]discovery.Identifier, 0, len(input))
	index := map[string]int{}
	for i, seed := range input {
		seed.DOI = discovery.NormalizeDOI(seed.DOI)
		seed.ProviderID = strings.TrimSpace(seed.ProviderID)
		if seed.DOI == "" && seed.ProviderID == "" {
			return nil, fmt.Errorf("seeds[%d]: provide a DOI or provider identifier", i)
		}
		key := "doi:" + seed.DOI
		if seed.DOI == "" {
			key = "provider:" + seed.ProviderID
		}
		if at, ok := index[key]; ok {
			if seeds[at].ProviderID == "" {
				seeds[at].ProviderID = seed.ProviderID
			}
			continue
		}
		index[key] = len(seeds)
		seeds = append(seeds, seed)
	}
	if len(seeds) == 0 {
		return nil, fmt.Errorf("seeds: provide at least one seed")
	}
	return seeds, nil
}

func validateWindow(from, to *int) error {
	for _, bound := range []struct {
		name  string
		value *int
	}{{"from_year", from}, {"to_year", to}} {
		if bound.value != nil && (*bound.value < 1800 || *bound.value > 2100) {
			return fmt.Errorf("%s: must be between 1800 and 2100", bound.name)
		}
	}
	if from != nil && to != nil && *from > *to {
		return fmt.Errorf("from_year: must not be after to_year")
	}
	return nil
}
