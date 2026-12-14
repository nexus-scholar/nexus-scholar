package citations

import (
	"context"
	"fmt"
	"strings"

	"app/internal/discovery"
)

// runLeg performs one seed/provider/direction read. Capability skips are
// returned as skipped legs, never failures.
func runLeg(ctx context.Context, provider discovery.Provider, providerKey, direction string, seed discovery.Identifier, options settings, globalRemaining int) LegResult {
	leg := LegResult{
		Provider: providerKey, Direction: direction, Seed: seed,
		FromYear: options.fromYear, ToYear: options.toYear,
		Status: LegComplete,
	}
	descriptor := provider.Describe()
	if !descriptor.Available {
		leg.Status = LegSkipped
		leg.SkipReason = descriptor.DisabledReason
		if leg.SkipReason == "" {
			leg.SkipReason = "provider is not available"
		}
		return leg
	}
	if !descriptor.Capabilities.SupportsCitation(direction) {
		leg.Status = LegSkipped
		leg.SkipReason = "provider does not support " + direction + " citation chasing"
		return leg
	}
	adapter, ok := discovery.CitationSupport(provider, direction)
	if !ok {
		leg.Status = LegSkipped
		leg.SkipReason = "provider does not implement citation reads"
		return leg
	}
	pageSize := options.pageSize
	maxPage := descriptor.Capabilities.MaxPageSize
	if maxPage <= 0 {
		maxPage = discovery.MaxPageSize
	}
	if maxPage < pageSize {
		pageSize = maxPage
	}
	reader := &legReader{
		adapter:         adapter,
		request:         discovery.CitationRequest{Seed: seed, Direction: direction, FromYear: options.fromYear, ToYear: options.toYear},
		provider:        providerKey,
		settings:        options,
		globalRemaining: globalRemaining,
		pageSize:        pageSize,
		leg:             leg,
		seen:            map[string]bool{},
		staged:          map[string]bool{},
	}
	reader.leg.Cap = reader.effectiveCap()
	return reader.read(ctx)
}

// legReader pages one leg. It is recreated per leg so no cursor, cap or
// duplicate state leaks between seeds, providers or directions.
type legReader struct {
	adapter         discovery.CitationProvider
	request         discovery.CitationRequest
	provider        string
	settings        settings
	globalRemaining int
	pageSize        int

	leg     LegResult
	cursor  discovery.Cursor
	seen    map[string]bool
	staged  map[string]bool
	fetched int
	pages   int
	total   *int
	bounded bool
	capped  bool
}

func (r *legReader) read(ctx context.Context) LegResult {
	for {
		if err := ctx.Err(); err != nil {
			return r.fail(ctx, err)
		}
		if source := r.stopSource(); source != "" {
			return r.stop(source)
		}
		batch, err := r.adapter.CitationPage(ctx, r.request, r.cursor, r.size())
		if err != nil {
			return r.fail(ctx, err)
		}
		r.pages++
		if batch.Total != nil {
			r.total = batch.Total
		}
		for _, warning := range batch.Warnings {
			r.leg.Warnings = appendNote(r.leg.Warnings, warning)
		}
		if batch.Bounded {
			r.bounded = true
		}
		if batch.Capped {
			r.capped = true
		}
		truncated := r.collect(batch)
		if truncated {
			return r.stop(r.stopSource())
		}
		if !batch.HasMore {
			return r.complete()
		}
		if len(batch.Records) == 0 {
			r.leg.Warnings = appendNote(r.leg.Warnings, "provider returned no records while reporting more pages; the leg ended capped rather than complete")
			return r.stop(CapPageBudget)
		}
		if batch.Next == r.cursor {
			r.leg.Warnings = appendNote(r.leg.Warnings, "provider returned a repeated page cursor; paging stopped before coverage was exhausted")
			return r.stop(CapPageBudget)
		}
		r.cursor = batch.Next
	}
}

// collect stages one page and reports whether a cap left records unread.
// Edges to page records that were dropped or left beyond a cap are not staged.
func (r *legReader) collect(batch discovery.CitationBatch) bool {
	truncated := false
	seenEndpoints := map[string]bool{}
	for _, record := range batch.Records {
		if record.Provider == "" {
			record.Provider = r.provider
		}
		endpoint := endpointKey(normalizeEndpoint(record.Endpoint()))
		if endpoint != "" {
			seenEndpoints[endpoint] = true
		}
		identity := recordIdentity(record)
		if identity == "" {
			r.leg.Warnings = appendNote(r.leg.Warnings, "dropped a citation record without a stable identifier")
			continue
		}
		if r.seen[identity] {
			r.leg.Warnings = appendNote(r.leg.Warnings, "dropped a provider record repeated across pages")
			continue
		}
		if r.stopSource() != "" {
			truncated = true
			continue
		}
		r.seen[identity] = true
		r.leg.records = append(r.leg.records, record)
		r.fetched++
		r.staged[endpoint] = true
	}
	for _, edge := range batch.Edges {
		edge.From, edge.To = normalizeEndpoint(edge.From), normalizeEndpoint(edge.To)
		staged := Edge{CitationEdge: edge, Leg: r.legRef()}
		if !staged.usable() {
			r.leg.Warnings = appendNote(r.leg.Warnings, "dropped a citation edge without identifiable endpoints")
			continue
		}
		if target := endpointKey(staged.To); seenEndpoints[target] && !r.staged[target] {
			continue
		}
		r.leg.edges = append(r.leg.edges, staged)
	}
	return truncated
}

func (r *legReader) size() int {
	size := r.pageSize
	if r.settings.perLegCap > 0 {
		if remaining := r.settings.perLegCap - r.fetched; remaining < size {
			size = remaining
		}
	}
	if r.globalRemaining >= 0 {
		if remaining := r.globalRemaining - r.fetched; remaining < size {
			size = remaining
		}
	}
	if size < 1 {
		return 1
	}
	return size
}

// stopSource names the first exhausted cap, with the global budget winning a
// tie because it bounds the whole chase rather than one leg.
func (r *legReader) stopSource() string {
	perLeg := r.settings.perLegCap > 0 && r.fetched >= r.settings.perLegCap
	global := r.globalRemaining >= 0 && r.fetched >= r.globalRemaining
	switch {
	case perLeg && global:
		if r.settings.perLegCap < r.globalRemaining {
			return CapPerLeg
		}
		return CapGlobal
	case perLeg:
		return CapPerLeg
	case global:
		return CapGlobal
	default:
		return ""
	}
}

// effectiveCap is the record budget available to the leg when it starts.
func (r *legReader) effectiveCap() int {
	switch {
	case r.settings.perLegCap > 0 && r.globalRemaining >= 0:
		if r.settings.perLegCap < r.globalRemaining {
			return r.settings.perLegCap
		}
		return r.globalRemaining
	case r.settings.perLegCap > 0:
		return r.settings.perLegCap
	case r.globalRemaining >= 0:
		return r.globalRemaining
	default:
		return 0
	}
}

func (r *legReader) stop(source string) LegResult {
	r.leg.Status = LegCapped
	if source == "" {
		source = CapProviderBound
	}
	r.leg.CapSource = source
	if source == CapGlobal && r.fetched == 0 {
		r.leg.Warnings = appendNote(r.leg.Warnings, "global citation cap reached before the leg ran")
	}
	return r.finish()
}

func (r *legReader) complete() LegResult {
	switch {
	case r.bounded || r.capped:
		r.leg.Status = LegCapped
		r.leg.CapSource = CapProviderBound
	case r.total != nil && *r.total > r.fetched:
		r.leg.Status = LegCapped
		r.leg.CapSource = CapProviderBound
		r.leg.Warnings = appendNote(r.leg.Warnings, fmt.Sprintf("provider reported %d results but returned %d; coverage is not complete", *r.total, r.fetched))
	default:
		r.leg.Status = LegComplete
	}
	return r.finish()
}

func (r *legReader) fail(ctx context.Context, err error) LegResult {
	failure := discovery.AsProviderError(r.provider, err)
	if ctx.Err() != nil {
		r.leg.cancelled = true
		r.leg.Error = failure
		r.leg.FailureReason = "cancelled"
		if r.fetched == 0 {
			r.leg.Status = LegFailed
		} else {
			r.leg.Status = LegPartial
		}
		return r.finish()
	}
	if r.pages == 0 && failure.Code == discovery.CodeNotFound {
		r.leg.Status = LegSkipped
		r.leg.SkipReason = "seed could not be resolved: " + failure.Message
		return r.finish()
	}
	r.leg.Error = failure
	r.leg.FailureReason = failure.Error()
	if r.fetched == 0 {
		r.leg.Status = LegFailed
	} else {
		r.leg.Status = LegPartial
	}
	return r.finish()
}

func (r *legReader) finish() LegResult {
	r.leg.Fetched = r.fetched
	r.leg.ReportedTotal = r.total
	r.leg.Bounded = r.bounded
	r.leg.Capped = r.leg.Status == LegCapped
	if !r.leg.Capped {
		r.leg.CapSource = ""
	}
	return r.leg
}

func (r *legReader) legRef() LegRef {
	return LegRef{Provider: r.provider, Direction: r.request.Direction, Seed: r.request.Seed}
}

// appendNote adds a trimmed, nonempty note once.
func appendNote(notes []string, note string) []string {
	note = strings.TrimSpace(note)
	if note == "" {
		return notes
	}
	for _, existing := range notes {
		if existing == note {
			return notes
		}
	}
	return append(notes, note)
}
