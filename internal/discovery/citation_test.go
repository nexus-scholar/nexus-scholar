package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestCapabilitiesDeclareCitationDirections(t *testing.T) {
	caps := Capabilities{References: true, Citations: true}
	raw, err := json.Marshal(caps)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"references":true`, `"citations":true`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("capability JSON %s does not contain %s", raw, want)
		}
	}
	if !caps.SupportsCitation(DirectionBackward) || !caps.SupportsCitation(DirectionForward) {
		t.Fatalf("declared directions were not supported: %+v", caps)
	}
	if caps.SupportsCitation("sideways") {
		t.Fatal("an unknown direction was accepted")
	}
	var zero Capabilities
	if zero.SupportsCitation(DirectionBackward) || zero.SupportsCitation(DirectionForward) {
		t.Fatalf("zero capabilities claimed citation support: %+v", zero)
	}
}

func TestCitationRequestValidatesDirectionSeedAndWindow(t *testing.T) {
	valid := CitationRequest{Seed: Identifier{DOI: "10.1/one"}, Direction: DirectionBackward}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid request refused: %v", err)
	}
	low, high, outOfRange := 2018, 2024, 1700
	for _, request := range []CitationRequest{
		{Seed: Identifier{DOI: "10.1/one"}, Direction: "sideways"},
		{Direction: DirectionForward},
		{Seed: Identifier{ProviderID: "W1"}, Direction: DirectionBackward, FromYear: &outOfRange},
		{Seed: Identifier{ProviderID: "W1"}, Direction: DirectionBackward, FromYear: &high, ToYear: &low},
	} {
		var failure *Invalid
		if err := request.Validate(); !errors.As(err, &failure) {
			t.Fatalf("request %+v mapped to %v, want an Invalid", request, err)
		}
	}
}

func TestCitationSupportChecksCapabilityPerDirection(t *testing.T) {
	fake := NewFake()
	if _, ok := CitationSupport(fake, DirectionBackward); !ok {
		t.Fatal("a capable fake was not supported for backward reads")
	}
	if _, ok := CitationSupport(fake, DirectionForward); !ok {
		t.Fatal("a capable fake was not supported for forward reads")
	}
	fake.Capabilities.References = false
	if _, ok := CitationSupport(fake, DirectionBackward); ok {
		t.Fatal("backward support survived a false capability")
	}
	if _, ok := CitationSupport(fake, DirectionForward); !ok {
		t.Fatal("forward support was lost with the backward flag")
	}
	plain := testProvider("plain", Capabilities{References: true})
	if _, ok := CitationSupport(plain, DirectionBackward); ok {
		t.Fatal("a provider without the citation adapter was supported")
	}
	if _, ok := CitationSupport(fake, "sideways"); ok {
		t.Fatal("an unknown direction was supported")
	}
}

func TestPlanCitationsSkipsProvidersThatCannotChase(t *testing.T) {
	chaser := NewFake()
	chaser.Key = "chaser"
	partial := NewFake()
	partial.Key = "partial"
	partial.Capabilities.Citations = false
	plain := testProvider("plain", Capabilities{References: true})
	disabled := NewFake()
	disabled.Key = "disabled"
	disabled.Available = false
	disabled.Disabled = "offline"
	engine := testEngine(chaser, partial, plain, disabled)

	request := CitationRequest{Seed: Identifier{DOI: "10.1/one"}, Direction: DirectionBackward}
	legs, err := engine.PlanCitations(request, []string{"chaser", "partial", "plain", "disabled"})
	if err != nil {
		t.Fatal(err)
	}
	byProvider := map[string]CitationLeg{}
	for _, leg := range legs {
		byProvider[leg.Provider] = leg
	}
	if byProvider["chaser"].Skipped {
		t.Fatalf("capable provider was skipped: %+v", byProvider["chaser"])
	}
	if byProvider["partial"].Skipped {
		t.Fatalf("backward-capable provider was skipped: %+v", byProvider["partial"])
	}
	if leg := byProvider["plain"]; !leg.Skipped || !strings.Contains(leg.SkipReason, "does not implement citation reads") {
		t.Fatalf("provider without an adapter was not skipped: %+v", leg)
	}
	if leg := byProvider["disabled"]; !leg.Skipped || leg.SkipReason != "offline" {
		t.Fatalf("disabled provider was not skipped: %+v", leg)
	}

	forward, err := engine.PlanCitations(CitationRequest{Seed: request.Seed, Direction: DirectionForward}, []string{"partial"})
	if err != nil {
		t.Fatal(err)
	}
	if len(forward) != 1 || !forward[0].Skipped || !strings.Contains(forward[0].SkipReason, "forward") {
		t.Fatalf("forward-incapable provider was not skipped: %+v", forward)
	}

	if _, err := engine.PlanCitations(request, []string{"unknown"}); err == nil {
		t.Fatal("an unknown provider was accepted")
	}
}

func TestFakeScriptsCitationPages(t *testing.T) {
	fake := NewFake()
	total := 2
	fake.CitationPages = map[string][]CitationBatch{
		DirectionBackward: {
			{
				Records: []Record{{Title: "One"}}, HasMore: true, Next: Cursor{Offset: 1},
				Total: &total, Bounded: true, Capped: true, Warnings: []string{"scripted"},
			},
			{Records: []Record{{ProviderID: "r2", Title: "Two", DOI: "https://doi.org/10.1/TWO"}}},
		},
	}
	request := CitationRequest{Seed: Identifier{ProviderID: "seed"}, Direction: DirectionBackward}
	page, err := fake.CitationPage(context.Background(), request, Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if page.Provider != "fake" || page.Direction != DirectionBackward || page.Seed.ProviderID != "seed" {
		t.Fatalf("page provenance defaults not applied: %+v", page)
	}
	if len(page.Records) != 1 || page.Records[0].Provider != "fake" || page.Records[0].ProviderID != "fake-one" {
		t.Fatalf("record defaults not applied: %+v", page.Records)
	}
	if len(page.Edges) != 1 || page.Edges[0].From != (CitationEndpoint{Provider: "fake", ProviderID: "seed"}) ||
		page.Edges[0].To != (CitationEndpoint{Provider: "fake", ProviderID: "fake-one"}) {
		t.Fatalf("derived edge = %+v", page.Edges)
	}
	if !page.HasMore || page.Next != (Cursor{Offset: 1}) || page.Total == nil || *page.Total != 2 ||
		!page.Bounded || !page.Capped || len(page.Warnings) != 1 {
		t.Fatalf("scripted page fields changed: %+v", page)
	}

	second, err := fake.CitationPage(context.Background(), request, Cursor{Offset: 1}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Records) != 1 || second.Records[0].ProviderID != "r2" || second.Edges[0].To.DOI != "10.1/two" {
		t.Fatalf("second page = %+v", second)
	}

	beyond, err := fake.CitationPage(context.Background(), request, Cursor{Offset: 5}, 10)
	if err != nil || len(beyond.Records) != 0 || len(beyond.Edges) != 0 {
		t.Fatalf("page beyond the script = %+v %v", beyond, err)
	}

	fake.CitationErr = errors.New("boom")
	if _, err := fake.CitationPage(context.Background(), request, Cursor{}, 10); err == nil {
		t.Fatal("scripted citation error was not returned")
	}
	var failure *Invalid
	if _, err := fake.CitationPage(context.Background(), CitationRequest{Seed: Identifier{DOI: "10.1/x"}, Direction: "sideways"}, Cursor{}, 10); !errors.As(err, &failure) {
		t.Fatalf("invalid request mapped to %v", err)
	}
}
