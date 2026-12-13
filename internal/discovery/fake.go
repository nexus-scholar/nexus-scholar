package discovery

import (
	"context"
	"strings"
)

// Fake is a deterministic in-memory provider. It performs no network access and
// exists so the engine, workspace persistence and HTTP surface can be tested
// and exercised offline.
type Fake struct {
	Key          string
	Label        string
	Available    bool
	Disabled     string
	Capabilities Capabilities
	Records      []Record
	Warnings     []string
	Err          error
	Gate         <-chan struct{}
}

func NewFake(records ...Record) *Fake {
	return &Fake{
		Key:       "fake",
		Label:     "Deterministic fixture",
		Available: true,
		Capabilities: Capabilities{
			Search: true, BooleanOperators: true, YearRange: true, CursorPaging: true,
			ResolveByDOI: true, MaxPageSize: MaxPageSize, MaxRecords: GlobalCeiling,
		},
		Records: records,
	}
}

func (f *Fake) Describe() Descriptor {
	capabilities := f.Capabilities
	if capabilities.MaxPageSize == 0 {
		capabilities.MaxPageSize = MaxPageSize
	}
	if capabilities.MaxRecords == 0 {
		capabilities.MaxRecords = GlobalCeiling
	}
	return Descriptor{
		Key: f.Key, Label: f.Label, Version: "fake-v1",
		Available: f.Available, DisabledReason: f.Disabled,
		Purposes:   []string{PurposeHarvest, PurposeExploratory, PurposeRecall},
		Credential: "not_required", Capabilities: capabilities,
	}
}

func (f *Fake) Translate(q Query) (TranslatedQuery, error) {
	if err := q.Validate(); err != nil {
		return TranslatedQuery{}, err
	}
	translated := TranslatedQuery{
		Provider: f.Key,
		Query:    q.Boolean(),
		Params:   []Param{{Name: "q", Value: q.Boolean()}},
		Applied:  []string{"concepts"},
	}
	if len(q.Languages) > 0 {
		translated.Unapplied = append(translated.Unapplied, "language")
		translated.Notes = append(translated.Notes, "fake provider records the requested languages but does not filter by them")
	}
	if q.FromYear != nil || q.ToYear != nil {
		translated.Unapplied = append(translated.Unapplied, "year_range")
		translated.Notes = append(translated.Notes, "fake provider records the requested year range but does not filter by it")
	}
	if q.OpenAccess {
		translated.Unapplied = append(translated.Unapplied, "open_access")
		translated.Notes = append(translated.Notes, "fake provider records the open-access request but does not filter by it")
	}
	return translated, nil
}

func (f *Fake) Fetch(ctx context.Context, translated TranslatedQuery, cursor Cursor, pageSize int) (Batch, error) {
	if f.Gate != nil {
		select {
		case <-f.Gate:
		case <-ctx.Done():
			return Batch{}, ctx.Err()
		}
	}
	if f.Err != nil {
		return Batch{}, f.Err
	}
	if pageSize < 1 {
		pageSize = DefaultPageSize
	}
	start := cursor.Offset
	if start < 0 {
		start = 0
	}
	end := start + pageSize
	if end > len(f.Records) {
		end = len(f.Records)
	}
	if start > len(f.Records) {
		start = len(f.Records)
	}
	total := len(f.Records)
	records := make([]Record, 0, end-start)
	for _, record := range f.Records[start:end] {
		if record.Provider == "" {
			record.Provider = f.Key
		}
		if record.ProviderID == "" {
			record.ProviderID = "fake-" + strings.ToLower(TitleKey(record.Title))
		}
		records = append(records, record)
	}
	batch := Batch{Records: records, Total: &total, Warnings: append([]string(nil), f.Warnings...)}
	if end < len(f.Records) {
		batch.HasMore = true
		batch.Next = Cursor{Offset: end}
	}
	return batch, nil
}

func (f *Fake) Resolve(_ context.Context, id Identifier) (Record, error) {
	doi := NormalizeDOI(id.DOI)
	for _, record := range f.Records {
		if doi != "" && NormalizeDOI(record.DOI) == doi {
			return record, nil
		}
		if id.ProviderID != "" && record.ProviderID == id.ProviderID {
			return record, nil
		}
	}
	return Record{}, &ProviderError{Provider: f.Key, Code: CodeNotFound, Message: "identifier not found"}
}
