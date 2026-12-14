package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

type Request struct {
	Purpose   string   `json:"purpose"`
	Providers []string `json:"providers,omitempty"`
	Query     Query    `json:"query"`
	Limit     int      `json:"limit,omitempty"`
	PageSize  int      `json:"page_size,omitempty"`
}

type PlannedLeg struct {
	Provider   string          `json:"provider"`
	Label      string          `json:"label"`
	Skipped    bool            `json:"skipped,omitempty"`
	SkipReason string          `json:"skip_reason,omitempty"`
	Cap        int             `json:"cap"`
	CapSource  string          `json:"cap_source"`
	PageSize   int             `json:"page_size"`
	Translated TranslatedQuery `json:"translated"`
}

type Plan struct {
	Purpose   string       `json:"purpose"`
	Query     Query        `json:"query"`
	QueryText string       `json:"query_text"`
	Legs      []PlannedLeg `json:"legs"`
	Warnings  []string     `json:"warnings"`
	Digest    string       `json:"digest"`
}

type LegResult struct {
	Provider      string          `json:"provider"`
	Status        string          `json:"status"`
	Cap           int             `json:"cap"`
	CapSource     string          `json:"cap_source"`
	PageSize      int             `json:"page_size"`
	Fetched       int             `json:"fetched"`
	ReportedTotal *int            `json:"reported_total,omitempty"`
	Translated    TranslatedQuery `json:"translated"`
	Notes         []string        `json:"notes,omitempty"`
	Error         *ProviderError  `json:"error,omitempty"`
	StartedAt     string          `json:"started_at,omitempty"`
	FinishedAt    string          `json:"finished_at,omitempty"`

	records []Record
}

type Result struct {
	Status         string      `json:"status"`
	Plan           Plan        `json:"plan"`
	Legs           []LegResult `json:"legs"`
	Records        []Record    `json:"records"`
	DuplicateCount int         `json:"duplicate_count"`
	Error          string      `json:"error,omitempty"`
	StartedAt      string      `json:"started_at"`
	FinishedAt     string      `json:"finished_at"`
}

type Engine struct {
	Registry      *Registry
	GlobalCeiling int
	Attempts      int
	RetryDelay    func(attempt int) time.Duration
	Concurrency   int
}

func NewEngine(registry *Registry) *Engine {
	return &Engine{Registry: registry}
}

func (e *Engine) Providers() []Descriptor {
	if e == nil || e.Registry == nil {
		return []Descriptor{}
	}
	return e.Registry.Descriptors()
}

// Plan validates and translates a request without touching the network.
func (e *Engine) Plan(request Request) (Plan, error) {
	plan := Plan{Purpose: request.Purpose, Warnings: []string{}}
	if !ValidPurpose(request.Purpose) {
		return plan, invalid("purpose", "use harvest, exploratory or recall")
	}
	query := request.Query.Normalize()
	if err := query.Validate(); err != nil {
		return plan, err
	}
	plan.Query = query
	plan.QueryText = query.Boolean()
	if e == nil || e.Registry == nil || len(e.Registry.Keys()) == 0 {
		return plan, invalid("providers", "no search providers are configured")
	}
	limit := request.Limit
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit < 1 || limit > 1_000_000 {
		return plan, invalid("limit", "must be between 1 and 1000000")
	}
	pageSize := request.PageSize
	if pageSize == 0 {
		pageSize = DefaultPageSize
	}
	if pageSize < 1 {
		return plan, invalid("page_size", "must be positive")
	}
	keys := request.Providers
	if len(keys) == 0 {
		keys = e.Registry.DefaultKeys()
	}
	if len(keys) > MaxProviders {
		return plan, invalid("providers", fmt.Sprintf("use at most %d providers", MaxProviders))
	}
	seen := map[string]bool{}
	for _, key := range keys {
		if key == "" || seen[key] {
			return plan, invalid("providers", "provider keys must be nonempty and unique")
		}
		seen[key] = true
		provider, ok := e.Registry.Provider(key)
		if !ok {
			return plan, invalid("providers", "unknown provider "+key)
		}
		plan.Legs = append(plan.Legs, e.planLeg(provider, key, plan.Purpose, query, limit, pageSize))
	}
	if len(plan.Legs) == 0 {
		return plan, invalid("providers", "provide at least one provider")
	}
	plan.Digest = planDigest(plan)
	return plan, nil
}

func (e *Engine) planLeg(provider Provider, key, purpose string, query Query, limit, pageSize int) PlannedLeg {
	descriptor := provider.Describe()
	leg := PlannedLeg{Provider: key, Label: descriptor.Label, CapSource: "request"}
	switch {
	case !descriptor.Available:
		leg.Skipped = true
		leg.SkipReason = descriptor.DisabledReason
		if leg.SkipReason == "" {
			leg.SkipReason = "provider is not available"
		}
	case !contains(descriptor.Purposes, purpose):
		leg.Skipped = true
		leg.SkipReason = "provider does not support " + purpose + " requests"
	}
	if leg.Skipped {
		return leg
	}
	leg.Cap = limit
	if max := descriptor.Capabilities.MaxRecords; max > 0 && max < leg.Cap {
		leg.Cap, leg.CapSource = max, "provider_ceiling"
	}
	if ceiling := e.ceiling(); ceiling < leg.Cap {
		leg.Cap, leg.CapSource = ceiling, "engine_ceiling"
	}
	leg.PageSize = pageSize
	maxPage := descriptor.Capabilities.MaxPageSize
	if maxPage <= 0 {
		maxPage = MaxPageSize
	}
	if maxPage < leg.PageSize {
		leg.PageSize = maxPage
	}
	translated, err := provider.Translate(query)
	if err != nil {
		leg.Skipped = true
		leg.SkipReason = err.Error()
		return leg
	}
	leg.Translated = translated
	return leg
}

// Resolve performs an optional known-item lookup through one registered
// provider. Adapters without identifier support are refused by capability
// rather than silently returning an empty result.
func (e *Engine) Resolve(ctx context.Context, providerKey string, id Identifier) (Record, error) {
	if e == nil || e.Registry == nil {
		return Record{}, &ProviderError{Provider: providerKey, Code: CodeBadRequest, Message: "no search providers are configured"}
	}
	provider, ok := e.Registry.Provider(providerKey)
	if !ok {
		return Record{}, &ProviderError{Provider: providerKey, Code: CodeBadRequest, Message: "unknown provider"}
	}
	resolver, ok := provider.(Resolver)
	if !ok || !provider.Describe().Capabilities.ResolveByDOI {
		return Record{}, &ProviderError{Provider: providerKey, Code: CodeBadRequest, Message: "provider does not support identifier lookups"}
	}
	record, err := resolver.Resolve(ctx, id)
	if err != nil {
		return Record{}, AsProviderError(providerKey, err)
	}
	if record.Provider == "" {
		record.Provider = providerKey
	}
	return record, nil
}

// Run executes a plan with one bounded, cancellable leg per provider. Provider
// failures stay on their leg; a run never discards a successful leg's records
// or claims coverage the provider did not report.
func (e *Engine) Run(ctx context.Context, plan Plan) Result {
	result := Result{Plan: plan, Legs: make([]LegResult, len(plan.Legs)), Records: []Record{}, StartedAt: timestamp()}
	for index, leg := range plan.Legs {
		result.Legs[index] = LegResult{
			Provider: leg.Provider, Cap: leg.Cap, CapSource: leg.CapSource, PageSize: leg.PageSize,
			Translated: leg.Translated, Notes: append([]string(nil), leg.Translated.Notes...),
		}
		if leg.Skipped {
			result.Legs[index].Status = LegSkipped
			result.Legs[index].Notes = append(result.Legs[index].Notes, leg.SkipReason)
		}
	}
	concurrency := e.Concurrency
	if concurrency < 1 {
		concurrency = 4
	}
	slots := make(chan struct{}, concurrency)
	var group sync.WaitGroup
	for index, leg := range plan.Legs {
		if leg.Skipped {
			continue
		}
		provider, ok := e.Registry.Provider(leg.Provider)
		if !ok {
			result.Legs[index].Status = LegSkipped
			result.Legs[index].Notes = append(result.Legs[index].Notes, "provider is no longer registered")
			continue
		}
		group.Add(1)
		go func(index int, leg PlannedLeg, provider Provider) {
			defer group.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			result.Legs[index] = e.runLeg(ctx, provider, leg)
		}(index, leg, provider)
	}
	group.Wait()
	for _, leg := range result.Legs {
		result.Records = append(result.Records, leg.records...)
	}
	result.DuplicateCount = annotateDuplicates(result.Records)
	result.Status, result.Error = runStatus(ctx, result.Legs)
	result.FinishedAt = timestamp()
	return result
}

func (e *Engine) runLeg(ctx context.Context, provider Provider, leg PlannedLeg) LegResult {
	result := LegResult{
		Provider: leg.Provider, Cap: leg.Cap, CapSource: leg.CapSource, PageSize: leg.PageSize,
		Translated: leg.Translated, Notes: append([]string(nil), leg.Translated.Notes...),
		StartedAt: timestamp(),
	}
	cursor := Cursor{}
	fetched := 0
	seenIDs := map[string]bool{}
	var total *int
	for {
		if ctx.Err() != nil {
			result.Status = LegCancelled
			result.Error = AsProviderError(leg.Provider, ctx.Err())
			break
		}
		size := leg.PageSize
		if remaining := leg.Cap - fetched; remaining > 0 && remaining < size {
			size = remaining
		}
		batch, err := e.fetch(ctx, provider, leg.Translated, cursor, size)
		if err != nil {
			failure := AsProviderError(leg.Provider, err)
			result.Error = failure
			if ctx.Err() != nil {
				result.Status = LegCancelled
			} else {
				result.Status = LegFailed
			}
			break
		}
		if batch.Total != nil {
			total = batch.Total
		}
		for _, warning := range batch.Warnings {
			result.Notes = appendNote(result.Notes, warning)
		}
		for _, record := range batch.Records {
			if fetched >= leg.Cap {
				break
			}
			if record.Provider == "" {
				record.Provider = leg.Provider
			}
			if strings.TrimSpace(record.ProviderID) == "" {
				result.Notes = appendNote(result.Notes, "dropped a record without a stable provider identifier")
				continue
			}
			identity := record.Provider + ":" + record.ProviderID
			if seenIDs[identity] {
				result.Notes = appendNote(result.Notes, "dropped a provider record repeated across pages")
				continue
			}
			seenIDs[identity] = true
			result.records = append(result.records, record)
			fetched++
		}
		if !batch.HasMore {
			result.Status = LegComplete
			break
		}
		if len(batch.Records) == 0 {
			// A provider that claims more pages but delivered nothing must not
			// be recorded as complete coverage.
			result.Notes = appendNote(result.Notes, "provider returned no records while reporting more pages; the leg ended capped rather than complete")
			result.Status = LegCapped
			break
		}
		if batch.Next == cursor {
			result.Notes = appendNote(result.Notes, "provider returned a repeated page cursor; paging stopped before coverage was exhausted")
			result.Status = LegCapped
			break
		}
		cursor = batch.Next
		if fetched >= leg.Cap {
			result.Status = LegCapped
			break
		}
	}
	result.Fetched = fetched
	result.ReportedTotal = total
	result.FinishedAt = timestamp()
	return result
}

func (e *Engine) fetch(ctx context.Context, provider Provider, translated TranslatedQuery, cursor Cursor, pageSize int) (Batch, error) {
	attempts := e.Attempts
	if attempts < 1 {
		attempts = 2
	}
	for attempt := 1; ; attempt++ {
		batch, err := provider.Fetch(ctx, translated, cursor, pageSize)
		if err == nil {
			return batch, nil
		}
		failure := AsProviderError(translated.Provider, err)
		if !failure.Retryable || attempt >= attempts || ctx.Err() != nil {
			return Batch{}, failure
		}
		delay := e.delay(attempt)
		if delay <= 0 {
			continue
		}
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return Batch{}, ctx.Err()
		}
	}
}

func (e *Engine) delay(attempt int) time.Duration {
	if e.RetryDelay != nil {
		return e.RetryDelay(attempt)
	}
	return time.Duration(attempt) * 250 * time.Millisecond
}

func (e *Engine) ceiling() int {
	if e.GlobalCeiling > 0 {
		return e.GlobalCeiling
	}
	return GlobalCeiling
}

func runStatus(ctx context.Context, legs []LegResult) (string, string) {
	ran, failed, incomplete := 0, 0, 0
	failureCode := ""
	for _, leg := range legs {
		switch leg.Status {
		case LegSkipped:
			incomplete++
			continue
		}
		ran++
		switch leg.Status {
		case LegFailed:
			failed++
			if leg.Error != nil && failureCode == "" {
				failureCode = leg.Error.Code
			}
		case LegCancelled:
			return RunCancelled, ""
		case LegCapped:
			incomplete++
		}
	}
	switch {
	case ran == 0:
		return RunFailed, "no configured provider could run this request"
	case failed == ran:
		if failureCode != "" {
			return RunFailed, "all provider legs failed: " + failureCode
		}
		return RunFailed, "all provider legs failed"
	case ctx.Err() != nil:
		return RunCancelled, ""
	case failed > 0 || incomplete > 0:
		return RunPartial, ""
	default:
		return RunSucceeded, ""
	}
}

func annotateDuplicates(records []Record) int {
	first := map[string]int{}
	count := 0
	for index := range records {
		key := records[index].Key()
		if key == "" {
			continue
		}
		if previous, seen := first[key]; seen {
			records[index].Duplicate = true
			records[index].DuplicateOf = records[previous].Provider + ":" + records[previous].ProviderID
			count++
			continue
		}
		first[key] = index
	}
	return count
}

// ComputedDigest recomputes the plan digest from its content so a persisted
// plan can be checked for tampering rather than trusted by its stored label.
func (p Plan) ComputedDigest() string {
	p.Digest = ""
	return planDigest(p)
}

func planDigest(plan Plan) string {
	raw, err := json.Marshal(struct {
		Purpose   string       `json:"purpose"`
		Query     Query        `json:"query"`
		QueryText string       `json:"query_text"`
		Legs      []PlannedLeg `json:"legs"`
	}{plan.Purpose, plan.Query, plan.QueryText, plan.Legs})
	if err != nil {
		return ""
	}
	return digest(raw)
}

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

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func timestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
