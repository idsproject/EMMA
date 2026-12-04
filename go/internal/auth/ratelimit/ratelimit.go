// Package ratelimit is an in-memory fixed-window rate limiter for the
// sign-in and password-reset endpoints. It is an addition beyond the Rails
// application (which had no throttling): attempts are counted per client IP
// and per account so that password guessing and reset-email flooding are
// slowed without locking accounts.
package ratelimit

import (
	"sync"
	"time"
)

// Limiter counts events per key within fixed windows.
type Limiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	now    func() time.Time
	counts map[string]*bucket
}

type bucket struct {
	start time.Time
	n     int
}

// New returns a limiter allowing limit events per key per window.
func New(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, now: time.Now, counts: map[string]*bucket{}}
}

// SetClock replaces the time source (tests).
func (l *Limiter) SetClock(now func() time.Time) { l.now = now }

// Allow records an event for each key and reports whether all of them are
// within the limit; when not, it returns how long until the earliest
// exhausted window resets.
func (l *Limiter) Allow(keys ...string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	ok := true
	var retry time.Duration
	for _, k := range keys {
		if k == "" {
			continue
		}
		b := l.counts[k]
		if b == nil || now.Sub(b.start) >= l.window {
			b = &bucket{start: now}
			l.counts[k] = b
		}
		b.n++
		if b.n > l.limit {
			ok = false
			if wait := b.start.Add(l.window).Sub(now); wait > retry {
				retry = wait
			}
		}
	}
	return ok, retry
}

// Blocked reports whether any key has exceeded the limit in its current
// window (without recording an event), and how long until it resets.
func (l *Limiter) Blocked(keys ...string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var retry time.Duration
	blocked := false
	for _, k := range keys {
		b := l.counts[k]
		if k == "" || b == nil || now.Sub(b.start) >= l.window || b.n < l.limit {
			continue
		}
		blocked = true
		if wait := b.start.Add(l.window).Sub(now); wait > retry {
			retry = wait
		}
	}
	return blocked, retry
}

// sweep drops expired buckets so that memory stays bounded.
func (l *Limiter) sweep(now time.Time) {
	if len(l.counts) < 10000 {
		return
	}
	for k, b := range l.counts {
		if now.Sub(b.start) >= l.window {
			delete(l.counts, k)
		}
	}
}
