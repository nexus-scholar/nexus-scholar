package httpx

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestLimiterSpacesRequests(t *testing.T) {
	current := time.Unix(0, 0)
	delays := []time.Duration{}
	limiter := NewLimiter(3 * time.Second)
	limiter.now = func() time.Time { return current }
	limiter.wait = func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		current = current.Add(delay)
		return nil
	}
	for range 3 {
		if err := limiter.Wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(delays) != 2 || delays[0] != 3*time.Second || delays[1] != 3*time.Second {
		t.Fatalf("delays = %v", delays)
	}
}

func TestLimiterHonoursCancellation(t *testing.T) {
	limiter := NewLimiter(time.Hour)
	if err := limiter.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	if err := limiter.Wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("the limiter slept instead of honouring cancellation")
	}
}

func TestLimiterWithoutIntervalIsFree(t *testing.T) {
	limiter := NewLimiter(0)
	limiter.now = func() time.Time {
		t.Fatal("the clock was read for an unlimited budget")
		return time.Time{}
	}
	if err := limiter.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	var missing *Limiter
	if err := missing.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
}

type countingTransport struct{ requests int }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.requests++
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
}

func TestThrottledWaitsBeforeDelegating(t *testing.T) {
	current := time.Unix(0, 0)
	delays := []time.Duration{}
	base := &countingTransport{}
	throttled := Throttle(base, 2*time.Second)
	throttled.Limiter.now = func() time.Time { return current }
	throttled.Limiter.wait = func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		current = current.Add(delay)
		return nil
	}
	request, err := http.NewRequest(http.MethodGet, "https://example.org/query", nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := throttled.RoundTrip(request); err != nil {
			t.Fatal(err)
		}
	}
	if base.requests != 2 {
		t.Fatalf("requests = %d", base.requests)
	}
	if len(delays) != 1 || delays[0] != 2*time.Second {
		t.Fatalf("delays = %v", delays)
	}
}

func TestThrottledDoesNotSendCancelledRequests(t *testing.T) {
	base := &countingTransport{}
	throttled := Throttle(base, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.org/query", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := throttled.RoundTrip(request); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if base.requests != 0 {
		t.Fatalf("a cancelled request reached the transport: %d", base.requests)
	}
}
