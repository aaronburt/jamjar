package auth

import (
	"sync"
	"time"
)

const (
	maxWrongGuesses = 10
	guessWindow     = 5 * time.Minute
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

func (l *GuessLimiter) Blocked() (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.forgetEndedWindow(now)
	if l.failures < maxWrongGuesses {
		return false, 0
	}
	return true, l.windowEnds.Sub(now)
}

func (l *GuessLimiter) RecordFailure() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.forgetEndedWindow(now)
	if l.failures == 0 {
		l.windowEnds = now.Add(guessWindow)
	}
	l.failures++
}

func (l *GuessLimiter) forgetEndedWindow(now time.Time) {
	if !now.Before(l.windowEnds) {
		l.failures = 0
	}
}
