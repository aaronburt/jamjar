package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func TestGuessLimiterBlocksAfterTenFailuresUntilTheWindowEnds(t *testing.T) {
	c := &clock{now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)}
	limiter := NewGuessLimiter(c.Now)

	for range 9 {
		limiter.RecordFailure(5 * time.Minute)
	}
	blocked, _ := limiter.Blocked(10)
	assert.False(t, blocked)

	c.now = c.now.Add(time.Minute)
	limiter.RecordFailure(5 * time.Minute)
	blocked, wait := limiter.Blocked(10)
	assert.True(t, blocked)
	assert.Equal(t, 4*time.Minute, wait)

	c.now = c.now.Add(4 * time.Minute)
	blocked, _ = limiter.Blocked(10)
	assert.False(t, blocked)
}

func TestGuessLimiterForgetsFailuresFromAnEarlierWindow(t *testing.T) {
	c := &clock{now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)}
	limiter := NewGuessLimiter(c.Now)

	for range 9 {
		limiter.RecordFailure(5 * time.Minute)
	}
	c.now = c.now.Add(5 * time.Minute)
	limiter.RecordFailure(5 * time.Minute)

	blocked, _ := limiter.Blocked(10)
	assert.False(t, blocked)
}
