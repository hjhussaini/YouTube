package app

import (
	"sync"
	"time"
)

type loginAttempt struct {
	count       int
	first       time.Time
	lockedUntil time.Time
}

type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string]*loginAttempt
	max      int
	window   time.Duration
	lockout  time.Duration
	now      func() time.Time
}

func newLoginLimiter(max int, window time.Duration, lockout time.Duration) *loginLimiter {
	return &loginLimiter{
		attempts: map[string]*loginAttempt{},
		max:      max,
		window:   window,
		lockout:  lockout,
		now:      time.Now,
	}
}

func (l *loginLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	attempt := l.attempts[key]
	if attempt == nil {
		l.attempts[key] = &loginAttempt{count: 1, first: now}
		return true
	}
	if !attempt.lockedUntil.IsZero() {
		if now.Before(attempt.lockedUntil) {
			return false
		}
		delete(l.attempts, key)
		return l.Allow(key)
	}
	if now.Sub(attempt.first) >= l.window {
		delete(l.attempts, key)
		return l.Allow(key)
	}
	attempt.count++
	if attempt.count > l.max {
		attempt.lockedUntil = now.Add(l.lockout)
		return false
	}
	return true
}

func (l *loginLimiter) Clear(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}
