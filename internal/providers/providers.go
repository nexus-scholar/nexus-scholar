// Package providers composes the live provider adapters from local
// configuration. Live access stays opt-in so a local review never calls the
// network by accident.
package providers

import (
	"net/http"
	"time"

	"app/internal/discovery"
	"app/internal/providers/arxiv"
	"app/internal/providers/biorxiv"
	"app/internal/providers/crossref"
	"app/internal/providers/httpx"
	"app/internal/providers/openalex"
	"app/internal/providers/pubmed"
	"app/internal/providers/semanticscholar"
)

// Request budgets follow each provider's published access policy with room to
// spare. Every provider gets its own limiter so one slow service never delays
// another.
const (
	// arXiv asks callers to leave three seconds between API requests.
	arxivInterval = 3 * time.Second
	// Semantic Scholar's shared pool serves about one request per second.
	semanticScholarInterval = time.Second
	// OpenAlex documents a polite pool around ten requests per second.
	openAlexInterval = 250 * time.Millisecond
	// Crossref has no hard published rate; stay well inside polite use.
	crossrefInterval = 250 * time.Millisecond
	// NCBI allows 3 requests per second per IP without an API key (10 with
	// one), so one request every 333ms stays inside the anonymous budget.
	pubmedInterval = 333 * time.Millisecond
	// bioRxiv documents no rate limit. A local-filter scan can issue dozens of
	// pages per Fetch, so pace it like the anonymous NCBI budget: one request
	// every 333ms is polite and keeps a rare-term scan from bursting.
	biorxivInterval = 333 * time.Millisecond
)

// Config takes credential lookups rather than values so a key saved in
// installation settings applies without restarting the process. Presence is
// reported by the adapters, never the value.
type Config struct {
	Live                  bool
	OpenAlexAPIKey        func() string
	SemanticScholarAPIKey func() string
	ContactEmail          func() string
	HTTPClient            *http.Client
}

func New(config Config) *discovery.Registry {
	return discovery.NewRegistry(
		openalex.New(openalex.Config{
			Enabled: config.Live, APIKey: config.OpenAlexAPIKey,
			HTTPClient: budgeted(config.HTTPClient, openAlexInterval),
		}),
		crossref.New(crossref.Config{
			Enabled: config.Live, Mailto: config.ContactEmail,
			HTTPClient: budgeted(config.HTTPClient, crossrefInterval),
		}),
		semanticscholar.New(semanticscholar.Config{
			Enabled: config.Live, APIKey: config.SemanticScholarAPIKey,
			HTTPClient: budgeted(config.HTTPClient, semanticScholarInterval),
		}),
		arxiv.New(arxiv.Config{
			Enabled: config.Live, HTTPClient: budgeted(config.HTTPClient, arxivInterval),
		}),
		pubmed.New(pubmed.Config{
			Enabled: config.Live, ContactEmail: config.ContactEmail,
			HTTPClient: budgeted(config.HTTPClient, pubmedInterval),
		}),
		// bioRxiv is registered last and opts out of the implicit plan; it
		// runs only when a protocol or caller names it.
		biorxiv.New(biorxiv.Config{
			Enabled: config.Live, HTTPClient: budgeted(config.HTTPClient, biorxivInterval),
		}),
	)
}

// budgeted copies the caller's client and gives the copy its own rate-limited
// transport, leaving the original client untouched for every other provider.
func budgeted(base *http.Client, interval time.Duration) *http.Client {
	if base == nil {
		base = &http.Client{Timeout: 20 * time.Second}
	}
	client := *base
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	client.Transport = httpx.Throttle(transport, interval)
	return &client
}
