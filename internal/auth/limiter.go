package auth

import (
	"sync"
	"time"
)

type GuessLimiter struct {
	mu         sync.Mutex
	now        func() time.Time
	failures   int
	windowEnds time.Time
}

func NewGuessLimiter(now func() time.Time) *GuessLimiter {
	return &GuessLimiter{now: now}
}

func (l *GuessLimiter) Blocked(most int) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.forgetEndedWindow(now)
	if l.failures < most {
		return false, 0
	}
	return true, l.windowEnds.Sub(now)
}

func (l *GuessLimiter) RecordFailure(wait time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.forgetEndedWindow(now)
	if l.failures == 0 {
		l.windowEnds = now.Add(wait)
	}
	l.failures++
}

func (l *GuessLimiter) forgetEndedWindow(now time.Time) {
	if !now.Before(l.windowEnds) {
		l.failures = 0
	}
}
