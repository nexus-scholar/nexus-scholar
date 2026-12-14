// Package httpx holds the shared, bounded JSON transport used by provider
// adapters. It maps HTTP outcomes to typed provider failures without exposing
// response bodies, request URLs or credentials.
package httpx

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"app/internal/discovery"
)

const maxBodyBytes = 8 << 20

// Get performs a bounded JSON GET. Extra headers carry provider credentials
// that must not appear in the URL; they are applied after the defaults.
func Get(ctx context.Context, client *http.Client, provider, rawURL string, headers http.Header) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, &discovery.ProviderError{Provider: provider, Code: discovery.CodeBadRequest, Message: "could not build the provider request"}
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "NexusScholar/1")
	for name, values := range headers {
		for _, value := range values {
			request.Header.Set(name, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &discovery.ProviderError{Provider: provider, Code: discovery.CodeNetwork, Message: "the provider could not be reached", Retryable: true}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodyBytes+1))
	if err != nil {
		return nil, &discovery.ProviderError{Provider: provider, Code: discovery.CodeNetwork, Message: "the provider response could not be read", Retryable: true}
	}
	if len(body) > maxBodyBytes {
		return nil, &discovery.ProviderError{Provider: provider, Code: discovery.CodeInvalidResponse, Message: "the provider response exceeded the size limit"}
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, ResponseError(provider, response.StatusCode)
	}
	return body, nil
}

func ResponseError(provider string, status int) *discovery.ProviderError {
	failure := &discovery.ProviderError{Provider: provider, Status: status}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		failure.Code = discovery.CodeAuth
		failure.Message = fmt.Sprintf("%s refused the request credentials (HTTP %d)", provider, status)
	case status == http.StatusTooManyRequests:
		failure.Code = discovery.CodeRateLimited
		failure.Message = fmt.Sprintf("%s rate limited the request (HTTP %d)", provider, status)
		failure.Retryable = true
	case status >= 500:
		failure.Code = discovery.CodeTemporary
		failure.Message = fmt.Sprintf("%s returned a temporary error (HTTP %d)", provider, status)
		failure.Retryable = true
	case status == http.StatusNotFound:
		failure.Code = discovery.CodeNotFound
		failure.Message = fmt.Sprintf("%s returned no result (HTTP %d)", provider, status)
	default:
		failure.Code = discovery.CodeBadRequest
		failure.Message = fmt.Sprintf("%s rejected the request (HTTP %d)", provider, status)
	}
	return failure
}
