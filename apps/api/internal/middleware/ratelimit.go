package middleware

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"skillradar/api/internal/api"
)

const (
	maxRateLimitEntries = 50_000
	rateLimitIdleTTL    = 10 * time.Minute
)

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type RateLimiter struct {
	mu      sync.Mutex
	entries map[string]*limiterEntry
	limit   rate.Limit
	burst   int
}

func NewRateLimiter(ctx context.Context, reqPerMin int) *RateLimiter {
	rl := &RateLimiter{
		entries: make(map[string]*limiterEntry),
		limit:   rate.Limit(float64(reqPerMin) / 60.0),
		burst:   reqPerMin,
	}
	go rl.janitor(ctx)
	return rl
}

func (rl *RateLimiter) Middleware(rule string) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := rule + ":" + GetClientIP(c)
		if allow, retryAfter := rl.allow(key, time.Now()); !allow {
			secs := int(math.Ceil(retryAfter.Seconds()))
			if secs < 1 {
				secs = 1
			}
			c.Header("Retry-After", strconv.Itoa(secs))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, api.ErrorResponse{
				Success: false,
				Error: api.ErrorBody{
					Code:      api.RATELIMITED,
					Message:   "Too many requests",
					RequestId: GetRequestID(c),
				},
			})
			return
		}
		c.Next()
	}
}

func (rl *RateLimiter) allow(key string, now time.Time) (bool, time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	entry, ok := rl.entries[key]
	if !ok {
		if len(rl.entries) >= maxRateLimitEntries {
			rl.evictLocked(now)
		}
		if len(rl.entries) >= maxRateLimitEntries {
			// Hard cap reached under attack: reject new IP buckets safely without unbounded RAM growth.
			return false, time.Second
		}
		entry = &limiterEntry{
			limiter:  rate.NewLimiter(rl.limit, rl.burst),
			lastSeen: now,
		}
		rl.entries[key] = entry
	} else {
		entry.lastSeen = now
	}

	res := entry.limiter.ReserveN(now, 1)
	if !res.OK() {
		return false, time.Second
	}
	delay := res.DelayFrom(now)
	if delay > 0 {
		res.CancelAt(now)
		return false, delay
	}
	return true, 0
}

func (rl *RateLimiter) janitor(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			rl.mu.Lock()
			rl.evictLocked(now)
			rl.mu.Unlock()
		}
	}
}

func (rl *RateLimiter) evictLocked(now time.Time) {
	cutoff := now.Add(-rateLimitIdleTTL)
	for k, e := range rl.entries {
		if e.lastSeen.Before(cutoff) {
			delete(rl.entries, k)
		}
	}
}
