// Package recon is the pure reconnaissance domain: frozen discovery pools,
// whole-word term evidence, the versioned distillation lexicon, deterministic
// pool distillation and the recon evaluation gates. It performs no I/O and
// depends only on the provider-neutral discovery records.
package recon

import (
	"encoding/json"

	"app/internal/discovery"
)

// Scope is the search metadata a pool was frozen from. It is the recon-side
// projection of a probe's query, kept with the records so a distillation can
// be traced back to what was asked for.
type Scope struct {
	Topic     string
	YearMin   *int
	YearMax   *int
	Languages []string
	LineageID string
}

func (s Scope) clone() Scope {
	out := Scope{Topic: s.Topic, LineageID: s.LineageID}
	if s.YearMin != nil {
		year := *s.YearMin
		out.YearMin = &year
	}
	if s.YearMax != nil {
		year := *s.YearMax
		out.YearMax = &year
	}
	out.Languages = append([]string(nil), s.Languages...)
	return out
}

// Pool is an immutable snapshot of provider records plus their scope.
// Construct it with NewPool; every accessor returns a copy, so no later caller
// can reorder the records or mutate what the fingerprint covers.
type Pool struct {
	scope   Scope
	records []discovery.Record
}

// NewPool freezes records and scope by copying them.
func NewPool(scope Scope, records []discovery.Record) Pool {
	frozen := make([]discovery.Record, len(records))
	for i, record := range records {
		frozen[i] = cloneRecord(record)
	}
	return Pool{scope: scope.clone(), records: frozen}
}

// Scope returns a copy of the pool's scope.
func (p Pool) Scope() Scope { return p.scope.clone() }

// Records returns a copy of the pool's records in their frozen order.
func (p Pool) Records() []discovery.Record {
	out := make([]discovery.Record, len(p.records))
	for i, record := range p.records {
		out[i] = cloneRecord(record)
	}
	return out
}

// Len is the number of records in the pool.
func (p Pool) Len() int { return len(p.records) }

// Subset returns a new Pool with the records keep accepts, preserving their
// original order. keep decides on a copy, so it cannot mutate the pool. A nil
// keep keeps every record.
func (p Pool) Subset(keep func(discovery.Record) bool) Pool {
	records := make([]discovery.Record, 0, len(p.records))
	for _, record := range p.records {
		candidate := cloneRecord(record)
		if keep == nil || keep(candidate) {
			records = append(records, candidate)
		}
	}
	return Pool{scope: p.scope.clone(), records: records}
}

// MarshalJSON renders the pool as the object that is canonicalized for its
// fingerprint. Optional scope fields are omitted when unset.
func (p Pool) MarshalJSON() ([]byte, error) {
	type poolJSON struct {
		Topic     string             `json:"topic"`
		YearMin   *int               `json:"year_min,omitempty"`
		YearMax   *int               `json:"year_max,omitempty"`
		Languages []string           `json:"languages,omitempty"`
		LineageID string             `json:"lineage_id"`
		Records   []discovery.Record `json:"records"`
	}
	records := p.records
	if records == nil {
		records = []discovery.Record{}
	}
	return json.Marshal(poolJSON{
		Topic:     p.scope.Topic,
		YearMin:   p.scope.YearMin,
		YearMax:   p.scope.YearMax,
		Languages: p.scope.Languages,
		LineageID: p.scope.LineageID,
		Records:   records,
	})
}

// CanonicalJSON is the pool's canonical serialization.
func (p Pool) CanonicalJSON() ([]byte, error) { return CanonicalJSON(p) }

// Fingerprint is "sha256:" followed by the lowercase hex digest of the pool's
// canonical JSON, the same construction as the oracle's pool_fingerprint.
func (p Pool) Fingerprint() (string, error) {
	canonical, err := p.CanonicalJSON()
	if err != nil {
		return "", err
	}
	return sha256Digest(canonical), nil
}

func cloneRecord(record discovery.Record) discovery.Record {
	out := record
	out.Authors = append([]string(nil), record.Authors...)
	if record.Year != nil {
		year := *record.Year
		out.Year = &year
	}
	return out
}
