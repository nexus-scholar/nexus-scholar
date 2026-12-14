package ai

import (
	"context"
	"strings"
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

// Probe sends a one-token request through the resolved connection. It makes no
// network call when nothing is configured and caches nothing; the caller
// decides when to run it and how long to keep the result.
func (g *Gateway) Probe(ctx context.Context) ProbeResult {
	resolved, _, err := g.resolve(ctx)
	if err != nil {
		return ProbeResult{Error: AsError(err)}
	}
	return g.probeConnection(ctx, resolved)
}

// ProbeConnection tests one saved connection by id. An empty id tests the
// resolved connection, matching Probe.
func (g *Gateway) ProbeConnection(ctx context.Context, connectionID string) ProbeResult {
	connectionID = strings.TrimSpace(connectionID)
	if connectionID == "" {
		return g.Probe(ctx)
	}
	connections, _, err := g.readConnections(ctx)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			failure := transportError("", ctx, ctxErr)
			return ProbeResult{Error: failure}
		}
		return ProbeResult{Error: &Error{Code: CodeNotConfigured, Message: "the model settings could not be read", cause: err}}
	}
	for _, candidate := range connections {
		if candidate.id != connectionID {
			continue
		}
		result := ProbeResult{Provider: string(candidate.kind), Model: candidate.model}
		if !usable(candidate) {
			result.Error = &Error{Code: CodeNotConfigured, Message: incompleteReason(candidate)}
			return result
		}
		probed := g.probeConnection(ctx, candidate)
		probed.Model = candidate.model
		return probed
	}
	return ProbeResult{Error: &Error{Code: CodeNotConfigured, Message: "the connection was not found"}}
}

func (g *Gateway) probeConnection(ctx context.Context, resolved connection) ProbeResult {
	provider := g.adapter(resolved)
	probeCtx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	started := time.Now()
	_, err := provider.Complete(probeCtx, Request{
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
