// Package ai is the provider-independent model gateway for Nexus Scholar.
// Task code builds a Request, calls Gateway.Complete and reads a Response; it
// never talks to a provider adapter directly. Adapters translate the neutral
// contract into one wire format (OpenAI-compatible chat completions or the
// Anthropic Messages API) and map every failure into the typed Error
// taxonomy. Prompts and provider responses are caller data: this package does
// not log or retain them.
package ai

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// Role is the author of one conversation message. System text travels in
// Request.System, never as a message role, so adapters can place it in the
// provider's dedicated system slot.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one turn of the conversation.
type Message struct {
	Role    Role
	Content string
}

// Request is the provider-neutral completion request. MaxTokens zero means
// DefaultMaxTokens; Temperature nil means the provider default.
type Request struct {
	System      string
	Messages    []Message
	JSONMode    bool
	MaxTokens   int
	Temperature *float64
}

// Bounds keep one request small enough to be a deliberate, budgetable call.
const (
	MaxSystemRunes   = 16_000
	MaxMessages      = 128
	MaxMessageRunes  = 32_000
	MaxRequestRunes  = 128_000
	DefaultMaxTokens = 1_024
	MaxTokensLimit   = 8_192
	MaxTemperature   = 2.0
)

// Validate bounds the request and rejects shapes an adapter cannot send.
func (r Request) Validate() error {
	if len(r.Messages) == 0 {
		return invalidRequest("request.messages", "provide at least one message")
	}
	if len(r.Messages) > MaxMessages {
		return invalidRequest("request.messages", fmt.Sprintf("use at most %d messages", MaxMessages))
	}
	if !utf8.ValidString(r.System) {
		return invalidRequest("request.system", "must be valid UTF-8 text")
	}
	if utf8.RuneCountInString(r.System) > MaxSystemRunes {
		return invalidRequest("request.system", fmt.Sprintf("use at most %d characters", MaxSystemRunes))
	}
	total := utf8.RuneCountInString(r.System)
	for i, message := range r.Messages {
		field := fmt.Sprintf("request.messages[%d]", i)
		switch message.Role {
		case RoleUser, RoleAssistant:
		default:
			return invalidRequest(field+".role", "use user or assistant")
		}
		if !utf8.ValidString(message.Content) {
			return invalidRequest(field+".content", "must be valid UTF-8 text")
		}
		if strings.TrimSpace(message.Content) == "" {
			return invalidRequest(field+".content", "must not be empty")
		}
		runes := utf8.RuneCountInString(message.Content)
		if runes > MaxMessageRunes {
			return invalidRequest(field+".content", fmt.Sprintf("use at most %d characters", MaxMessageRunes))
		}
		total += runes
	}
	if total > MaxRequestRunes {
		return invalidRequest("request", fmt.Sprintf("use at most %d characters in total", MaxRequestRunes))
	}
	if r.MaxTokens < 0 || r.MaxTokens > MaxTokensLimit {
		return invalidRequest("request.max_tokens", fmt.Sprintf("must be between 0 and %d", MaxTokensLimit))
	}
	if r.Temperature != nil {
		temperature := *r.Temperature
		if math.IsNaN(temperature) || math.IsInf(temperature, 0) || temperature < 0 || temperature > MaxTemperature {
			return invalidRequest("request.temperature", fmt.Sprintf("must be between 0 and %.0f", MaxTemperature))
		}
	}
	return nil
}

func (r Request) maxTokens() int {
	if r.MaxTokens <= 0 {
		return DefaultMaxTokens
	}
	return r.MaxTokens
}

// StopReason is the normalized reason generation stopped.
type StopReason string

const (
	StopEnd           StopReason = "end"
	StopLength        StopReason = "length"
	StopContentFilter StopReason = "content_filter"
	StopOther         StopReason = "other"
)

// Usage is the provider-reported token accounting; zero means unreported.
type Usage struct {
	InputTokens  int
	OutputTokens int
}

// Response is one completion. Provider names the stored connection profile
// (for example "anthropic" or "gemini"), not the wire format.
type Response struct {
	Text       string
	Provider   string
	Model      string
	Usage      Usage
	StopReason StopReason
}

// Provider is one adapter instance. Gateway routes to it; task code should
// not construct adapters.
type Provider interface {
	Name() string
	Model() string
	Complete(ctx context.Context, request Request) (Response, error)
}
