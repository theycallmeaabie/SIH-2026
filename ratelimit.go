package main

import (
	"sync"
	"time"
)

// perDriverRateLimiter enforces a minimum interval between accepted location
// reports for a given driver (server rate limit: at most one report per 5s).
type perDriverRateLimiter struct {
	mu       sync.Mutex
	minGap   time.Duration
	lastSeen map[int64]time.Time
}

func newPerDriverRateLimiter(minGap time.Duration) *perDriverRateLimiter {
	return &perDriverRateLimiter{minGap: minGap, lastSeen: make(map[int64]time.Time)}
}

// Allow reports whether a request from userID at now should be accepted. It
// records now as the last-accepted time when it returns true.
func (l *perDriverRateLimiter) Allow(userID int64, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if last, ok := l.lastSeen[userID]; ok && now.Sub(last) < l.minGap {
		return false
	}
	l.lastSeen[userID] = now
	return true
}
