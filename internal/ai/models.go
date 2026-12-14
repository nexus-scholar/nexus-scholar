package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Model list bounds keep a hostile or broken endpoint from filling memory or
// the settings UI.
const (
	maxModels     = 500
	maxModelRunes = 200
	maxRedirects  = 3
)

// ModelSource is one endpoint to ask for its model list. APIKey is used for
// this request only and is never echoed in a result or error.
type ModelSource struct {
	Kind    Kind
	BaseURL string
	APIKey  string
}

// ListModels queries a provider's model list with bounded transport: the
// caller's deadline (or ProbeTimeout), a 1 MiB response cap, http/https only
// and a redirect limit. Failures stay in the typed taxonomy and never carry
// the key or the provider body.
func ListModels(ctx context.Context, client *http.Client, source ModelSource) ([]string, error) {
	if !KnownKind(source.Kind) {
		return nil, invalidRequest("kind", "use a known provider kind")
	}
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > ProbeTimeout {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, ProbeTimeout)
		defer cancel()
	}
	baseURL := normalizeBaseURL(source.BaseURL, defaultBaseURL(source.Kind))
	endpoint := baseURL + "/models"
	if err := validateModelEndpoint(endpoint); err != nil {
		return nil, err
	}
	if client == nil {
		client = newModelHTTPClient()
	} else if client.CheckRedirect == nil {
		clone := *client
		clone.CheckRedirect = limitRedirects
		client = &clone
	}
	headers := http.Header{}
	key := strings.TrimSpace(source.APIKey)
	if source.Kind == KindAnthropic {
		headers.Set("anthropic-version", anthropicVersion)
		if key != "" {
			headers.Set("x-api-key", key)
		}
	} else if key != "" {
		headers.Set("Authorization", "Bearer "+key)
	}
	body, err := getJSON(ctx, client, string(source.Kind), endpoint, headers)
	if err != nil {
		return nil, err
	}
	models, err := parseModelList(source.Kind, body)
	if err != nil {
		return nil, err
	}
	return models, nil
}

func validateModelEndpoint(endpoint string) error {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return invalidRequest("base_url", "provide a valid http or https URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return invalidRequest("base_url", "base URL must use http or https")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return invalidRequest("base_url", "base URL must not include a query or fragment")
	}
	return nil
}

func newModelHTTPClient() *http.Client {
	return &http.Client{Timeout: DefaultTimeout, CheckRedirect: limitRedirects}
}

func limitRedirects(request *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("too many redirects")
	}
	if request.URL.Scheme != "http" && request.URL.Scheme != "https" {
		return errors.New("unsupported redirect scheme")
	}
	return nil
}

type modelEnvelope struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
	Models json.RawMessage `json:"models"`
}

func parseModelList(kind Kind, body []byte) ([]string, error) {
	var envelope modelEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, invalidResponse(string(kind), "the provider returned a malformed model list")
	}
	ids := make([]string, 0, len(envelope.Data))
	for _, item := range envelope.Data {
		ids = append(ids, item.ID)
	}
	if len(ids) == 0 && len(envelope.Models) > 0 {
		var objects []struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(envelope.Models, &objects) == nil {
			for _, item := range objects {
				ids = append(ids, item.ID)
			}
		} else {
			var names []string
			if json.Unmarshal(envelope.Models, &names) == nil {
				ids = append(ids, names...)
			}
		}
	}
	seen := map[string]bool{}
	models := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if kind == KindGemini {
			id = strings.TrimPrefix(id, "models/")
		}
		if id == "" || seen[id] || utf8.RuneCountInString(id) > maxModelRunes {
			continue
		}
		seen[id] = true
		clean := true
		for _, r := range id {
			if unicode.IsControl(r) {
				clean = false
				break
			}
		}
		if !clean {
			continue
		}
		models = append(models, id)
		if len(models) == maxModels {
			break
		}
	}
	sort.Strings(models)
	return models, nil
}
