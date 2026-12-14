package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// ErrorCode classifies a gateway failure so callers can decide what to show
// or retry without parsing provider text.
type ErrorCode string

const (
	CodeNotConfigured  ErrorCode = "not_configured"
	CodeAuth           ErrorCode = "auth"
	CodeRateLimited    ErrorCode = "rate_limited"
	CodeQuota          ErrorCode = "quota"
	CodeInvalidRequest ErrorCode = "invalid_request"
	CodeServer         ErrorCode = "server"
	// CodeNetwork covers unreachable transports and cancelled requests; a
	// deadline is CodeTimeout.
	CodeNetwork         ErrorCode = "network"
	CodeTimeout         ErrorCode = "timeout"
	CodeInvalidResponse ErrorCode = "invalid_response"
)

// Error is the only failure type the gateway returns. Message is built from
// fixed text and an HTTP status; it never contains a key, a header or provider
// body. The cause is available to errors.Is/As but is not printed.
type Error struct {
	Code      ErrorCode
	Provider  string
	Status    int
	Message   string
	Retryable bool
	cause     error
}

func (e *Error) Error() string {
	message := e.Message
	if message == "" {
		message = string(e.Code)
	}
	if e.Provider != "" {
		return e.Provider + ": " + message
	}
	return message
}

func (e *Error) Unwrap() error { return e.cause }

// AsError returns the typed gateway error in err's chain, or nil.
func AsError(err error) *Error {
	var failure *Error
	if errors.As(err, &failure) {
		return failure
	}
	return nil
}

// CodeOf reports the gateway code for err, or "" when err is not a gateway
// error.
func CodeOf(err error) ErrorCode {
	if failure := AsError(err); failure != nil {
		return failure.Code
	}
	return ""
}

func invalidRequest(field, message string) *Error {
	return &Error{Code: CodeInvalidRequest, Message: field + ": " + message}
}

func invalidResponse(provider, message string) *Error {
	return &Error{Code: CodeInvalidResponse, Provider: provider, Message: message}
}

// responseError maps an HTTP status to the taxonomy. body is read only to
// distinguish quota exhaustion from rate limiting; none of it is copied into
// the message.
func responseError(provider string, status int, body []byte) *Error {
	failure := &Error{Provider: provider, Status: status}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		failure.Code = CodeAuth
		failure.Message = fmt.Sprintf("the provider refused the credentials (HTTP %d)", status)
	case status == http.StatusPaymentRequired:
		failure.Code = CodeQuota
		failure.Message = fmt.Sprintf("the provider account has no remaining quota (HTTP %d)", status)
	case status == http.StatusTooManyRequests:
		if isQuotaBody(body) {
			failure.Code = CodeQuota
			failure.Message = fmt.Sprintf("the provider account has no remaining quota (HTTP %d)", status)
		} else {
			failure.Code = CodeRateLimited
			failure.Message = fmt.Sprintf("the provider rate limited the request (HTTP %d)", status)
			failure.Retryable = true
		}
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		failure.Code = CodeTimeout
		failure.Message = fmt.Sprintf("the provider timed out (HTTP %d)", status)
		failure.Retryable = true
	case status >= 500:
		failure.Code = CodeServer
		failure.Message = fmt.Sprintf("the provider returned a temporary error (HTTP %d)", status)
		failure.Retryable = true
	default:
		failure.Code = CodeInvalidRequest
		failure.Message = fmt.Sprintf("the provider rejected the request (HTTP %d)", status)
	}
	return failure
}

// isQuotaBody recognizes provider error codes that mean an exhausted account
// rather than a transient rate limit. Only the code and type fields are read.
func isQuotaBody(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	var envelope struct {
		Error struct {
			Code string `json:"code"`
			Type string `json:"type"`
		} `json:"error"`
		Code string `json:"code"`
		Type string `json:"type"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return false
	}
	for _, marker := range []string{envelope.Error.Code, envelope.Error.Type, envelope.Code, envelope.Type} {
		marker = strings.ToLower(marker)
		if strings.Contains(marker, "quota") || strings.Contains(marker, "billing") {
			return true
		}
	}
	return false
}

// transportError classifies a failed HTTP round trip. The raw error is never
// wrapped: it can embed the request URL, so only the sanitized sentinels are
// kept for errors.Is.
func transportError(provider string, ctx context.Context, err error) *Error {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
		return &Error{Code: CodeTimeout, Provider: provider, Message: "the request timed out", Retryable: true, cause: context.DeadlineExceeded}
	case errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled):
		return &Error{Code: CodeNetwork, Provider: provider, Message: "the request was cancelled", cause: context.Canceled}
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return &Error{Code: CodeTimeout, Provider: provider, Message: "the request timed out", Retryable: true, cause: context.DeadlineExceeded}
	}
	return &Error{Code: CodeNetwork, Provider: provider, Message: "the provider could not be reached", Retryable: true}
}
