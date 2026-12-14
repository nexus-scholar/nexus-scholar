package ai

import (
	"context"
	"time"
)

// ProbeTimeout bounds one explicit connection test even when the caller has no
// deadline of its own.
const ProbeTimeout = 15 * time.Second

// ProbeResult is one connection test. Error is redacted to the typed taxonomy
// and never carries the key, headers or provider body.
type ProbeResult struct {
	Available bool
	Provider  string
	Model     string
	Latency   time.Duration
	Error     *Error
}

// Probe sends a one-token request through the active profile. It makes no
// network call when nothing is configured and caches nothing; the caller
// decides when to run it and how long to keep the result.
func (g *Gateway) Probe(ctx context.Context) ProbeResult {
	resolved, _, err := g.resolve(ctx)
	if err != nil {
		return ProbeResult{Error: AsError(err)}
	}
	provider := g.adapter(resolved)
	probeCtx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	started := time.Now()
	_, err = provider.Complete(probeCtx, Request{
		Messages:  []Message{{Role: RoleUser, Content: "Reply with OK."}},
		MaxTokens: 1,
	})
	result := ProbeResult{Provider: provider.Name(), Model: provider.Model(), Latency: time.Since(started)}
	if err != nil {
		result.Error = AsError(err)
		if result.Error == nil {
			result.Error = &Error{Code: CodeInvalidResponse, Provider: provider.Name(), Message: "the connection probe failed"}
		}
		return result
	}
	result.Available = true
	return result
}
