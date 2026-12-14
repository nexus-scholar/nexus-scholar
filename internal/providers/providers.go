// Package providers composes the live provider adapters from local
// configuration. Live access stays opt-in so a local review never calls the
// network by accident.
package providers

import (
	"net/http"
	"time"

	"app/internal/discovery"
	"app/internal/providers/crossref"
	"app/internal/providers/openalex"
	"app/internal/providers/semanticscholar"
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
	client := config.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	return discovery.NewRegistry(
		openalex.New(openalex.Config{
			Enabled: config.Live, APIKey: config.OpenAlexAPIKey, HTTPClient: client,
		}),
		crossref.New(crossref.Config{
			Enabled: config.Live, Mailto: config.ContactEmail, HTTPClient: client,
		}),
		semanticscholar.New(semanticscholar.Config{
			Enabled: config.Live, APIKey: config.SemanticScholarAPIKey, HTTPClient: client,
		}),
	)
}
