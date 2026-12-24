package api

import (
	"sync"
	"time"
)

// loginLimiter tracks failed login attempts per key within a sliding window.
type loginLimiter struct {
	mu        sync.Mutex
	fails     map[string][]time.Time
	max       int
	window    time.Duration
	now       func() time.Time
	lastClean time.Time
}

func newLoginLimiter(max int, window time.Duration) *loginLimiter {
	return &loginLimiter{fails: make(map[string][]time.Time), max: max, window: window, now: time.Now}
}

func (l *loginLimiter) cleanLocked(now time.Time) {
	if now.Sub(l.lastClean) < l.window {
		return
	}
	cutoff := now.Add(-l.window)
	for key, list := range l.fails {
		kept := list[:0]
		for _, t := range list {
			if t.After(cutoff) {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(l.fails, key)
		} else {
			l.fails[key] = kept
		}
	}
	l.lastClean = now
}

func (l *loginLimiter) pruneLocked(key string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	list := l.fails[key]
	kept := list[:0]
	for _, t := range list {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.fails, key)
		return nil
	}
	l.fails[key] = kept
	return kept
}

// Blocked reports whether the key is rate limited and the retry-after duration.
func (l *loginLimiter) Blocked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.cleanLocked(now)
	list := l.pruneLocked(key, now)
	if len(list) >= l.max {
		retry := list[0].Add(l.window).Sub(now)
		if retry < 0 {
			retry = 0
		}
		return true, retry
	}
	return false, 0
}

func (l *loginLimiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.cleanLocked(now)
	list := l.pruneLocked(key, now)
	l.fails[key] = append(list, now)
}

func (l *loginLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}

type limitBucket struct {
	start time.Time
	count int
}

// windowLimiter is a fixed-window counter limiter used for tracking endpoints.
type windowLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*limitBucket
	limit     int
	window    time.Duration
	now       func() time.Time
	lastClean time.Time
}

func newWindowLimiter(limit int, window time.Duration) *windowLimiter {
	return &windowLimiter{buckets: make(map[string]*limitBucket), limit: limit, window: window, now: time.Now}
}

func (l *windowLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastClean) > l.window {
		for k, b := range l.buckets {
			if now.Sub(b.start) >= l.window {
				delete(l.buckets, k)
			}
		}
		l.lastClean = now
	}
	b, ok := l.buckets[key]
	if !ok || now.Sub(b.start) >= l.window {
		l.buckets[key] = &limitBucket{start: now, count: 1}
		return true
	}
	if b.count >= l.limit {
		return false
	}
	b.count++
	return true
}
