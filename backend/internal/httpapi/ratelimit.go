package httpapi

import (
	"math"
	"sync"
	"time"
)

// limiter is a per-key token bucket. Each key may burst up to perMinute
// requests and refills continuously at perMinute per minute.
type limiter struct {
	mu        sync.Mutex
	perMinute float64
	buckets   map[string]*bucket
	now       func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

const maxBuckets = 10_000

func newLimiter(perMinute int, now func() time.Time) *limiter {
	if perMinute <= 0 {
		return nil
	}
	if now == nil {
		now = time.Now
	}
	return &limiter{perMinute: float64(perMinute), buckets: map[string]*bucket{}, now: now}
}

// allow consumes a token for key. When none is left it returns false and how
// long until the next token is available.
func (l *limiter) allow(key string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= maxBuckets {
			l.prune(now)
		}
		b = &bucket{tokens: l.perMinute, last: now}
		l.buckets[key] = b
	}
	refill := now.Sub(b.last).Minutes() * l.perMinute
	b.tokens, b.last = math.Min(l.perMinute, b.tokens+refill), now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.perMinute * float64(time.Minute))
	return false, wait
}

// prune drops buckets that have fully refilled; they carry no state.
func (l *limiter) prune(now time.Time) {
	for key, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Minutes()*l.perMinute >= l.perMinute {
			delete(l.buckets, key)
		}
	}
}
