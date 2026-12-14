package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// DefaultTimeout bounds one provider call when the caller does not inject a
// client. Callers with a tighter budget should pass their own client or a
// context deadline.
const DefaultTimeout = 60 * time.Second

// maxResponseBytes caps a provider body before it is decoded. A completion is
// small; anything larger is a fault or an attack, not a useful answer.
const maxResponseBytes = 1 << 20

func newHTTPClient() *http.Client { return &http.Client{Timeout: DefaultTimeout} }

// postJSON sends one bounded JSON request and returns a successful body. Every
// failure is a typed *Error; the provider body, URL and headers never reach it.
func postJSON(ctx context.Context, client *http.Client, provider, endpoint string, headers http.Header, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, invalidRequest("request", "could not be encoded")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, &Error{Code: CodeInvalidRequest, Provider: provider, Message: "the provider endpoint is not a valid URL"}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "NexusScholar/1")
	for name, values := range headers {
		for _, value := range values {
			request.Header.Set(name, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, transportError(provider, ctx, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, &Error{Code: CodeNetwork, Provider: provider, Message: "the provider response could not be read", Retryable: true}
	}
	if len(body) > maxResponseBytes {
		return nil, invalidResponse(provider, "the provider response exceeded the size limit")
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, responseError(provider, response.StatusCode, body)
	}
	return body, nil
}
