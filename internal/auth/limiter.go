package auth

import (
	"sync"
	"time"
)

// LoginLimiter implements a per-IP and per-username sliding-window failure
// limiter with lockout, per docs/CONFIGURATION.md (FERRY_LOGIN_MAX_FAILS /
// FERRY_LOGIN_WINDOW).
type LoginLimiter struct {
	mu       sync.Mutex
	maxFails int
	window   time.Duration
	fails    map[string][]time.Time
}

func NewLoginLimiter(maxFails int, window time.Duration) *LoginLimiter {
	return &LoginLimiter{maxFails: maxFails, window: window, fails: map[string][]time.Time{}}
}

// Allow reports whether a login attempt for key (ip or "ip|username") may
// proceed, and if not, the number of seconds until it may retry.
func (l *LoginLimiter) Allow(key string) (allowed bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	times := l.prune(key, now)
	if len(times) >= l.maxFails {
		oldest := times[0]
		retryAfter = l.window - now.Sub(oldest)
		if retryAfter < 0 {
			retryAfter = 0
		}
		return false, retryAfter
	}
	return true, 0
}

// RecordFailure records a failed attempt for key.
func (l *LoginLimiter) RecordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	times := l.prune(key, now)
	times = append(times, now)
	l.fails[key] = times
}

// RecordSuccess clears the window for key.
func (l *LoginLimiter) RecordSuccess(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}

func (l *LoginLimiter) prune(key string, now time.Time) []time.Time {
	times := l.fails[key]
	cutoff := now.Add(-l.window)
	i := 0
	for i < len(times) && times[i].Before(cutoff) {
		i++
	}
	times = times[i:]
	l.fails[key] = times
	return times
}
