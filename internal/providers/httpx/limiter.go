package httpx

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// Limiter is one provider's request budget. Callers reserve successive start
// slots under the mutex, so concurrent pages from the same provider are spaced
// instead of bursting. Every provider owns its own Limiter; nothing is shared
// across providers.
type Limiter struct {
	interval time.Duration
	mu       sync.Mutex
	next     time.Time

	now  func() time.Time
	wait func(context.Context, time.Duration) error
}

func NewLimiter(interval time.Duration) *Limiter {
	return &Limiter{interval: interval, now: time.Now, wait: waitFor}
}

// Wait blocks until the caller's slot is due. A cancelled context abandons the
// wait instead of sleeping through it.
func (l *Limiter) Wait(ctx context.Context) error {
	if l == nil || l.interval <= 0 {
		return nil
	}
	l.mu.Lock()
	now := l.now()
	slot := l.next
	if slot.Before(now) {
		slot = now
	}
	l.next = slot.Add(l.interval)
	l.mu.Unlock()
	if delay := slot.Sub(now); delay > 0 {
		if err := l.wait(ctx, delay); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func waitFor(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Throttled applies one provider's Limiter before delegating to Base.
type Throttled struct {
	Base    http.RoundTripper
	Limiter *Limiter
}

// Throttle wraps a transport with one provider's request budget.
func Throttle(base http.RoundTripper, interval time.Duration) *Throttled {
	if base == nil {
		base = http.DefaultTransport
	}
	return &Throttled{Base: base, Limiter: NewLimiter(interval)}
}

func (t *Throttled) RoundTrip(request *http.Request) (*http.Response, error) {
	if t.Limiter != nil {
		if err := t.Limiter.Wait(request.Context()); err != nil {
			return nil, err
		}
	}
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(request)
}
