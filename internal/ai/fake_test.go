package ai

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestFakeDefaultIsDeterministic(t *testing.T) {
	fake := NewFake()
	first, err := fake.Complete(context.Background(), validRequest())
	if err != nil {
		t.Fatal(err)
	}
	second, err := fake.Complete(context.Background(), validRequest())
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("fake output changed between calls: %+v vs %+v", first, second)
	}
	if first.Text != `{"ok":true}` || first.Provider != "fake" || first.Model != "fake-deterministic-v1" || first.StopReason != StopEnd {
		t.Fatalf("response = %+v", first)
	}
}

func TestFakeScriptedResponse(t *testing.T) {
	fake := &Fake{Text: `{"scripted":true}`, StopReason: StopLength, Usage: Usage{InputTokens: 3, OutputTokens: 2}}
	response, err := fake.Complete(context.Background(), validRequest())
	if err != nil {
		t.Fatal(err)
	}
	if response.Text != `{"scripted":true}` || response.StopReason != StopLength ||
		response.Usage != (Usage{InputTokens: 3, OutputTokens: 2}) {
		t.Fatalf("response = %+v", response)
	}
}

func TestFakeErrorAndValidation(t *testing.T) {
	want := errors.New("scripted failure")
	fake := &Fake{Err: want}
	if _, err := fake.Complete(context.Background(), validRequest()); !errors.Is(err, want) {
		t.Fatalf("error = %v, want scripted failure", err)
	}
	if _, err := fake.Complete(context.Background(), Request{}); CodeOf(err) != CodeInvalidRequest {
		t.Fatalf("error = %v, want invalid_request", err)
	}
}

func TestFakeGateRespectsCancellation(t *testing.T) {
	gate := make(chan struct{})
	defer close(gate)
	fake := &Fake{Gate: gate}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := fake.Complete(ctx, validRequest())
	if CodeOf(err) != CodeNetwork || !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want cancellation", err)
	}
	if failure := AsError(err); failure == nil || failure.Retryable {
		t.Fatalf("error = %+v, want non-retryable", failure)
	}
}

func TestFakeNeverLeaksSecretInError(t *testing.T) {
	fake := &Fake{Err: &Error{Code: CodeAuth, Provider: "fake", Message: "the provider refused the credentials (HTTP 401)"}}
	_, err := fake.Complete(context.Background(), validRequest())
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("error leaked a secret: %q", err.Error())
	}
}
