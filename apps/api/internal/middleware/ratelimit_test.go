package middleware

import (
	"context"
	"testing"
	"time"
)

func TestRateLimiterEnforcesBurstAndEvicts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rl := NewRateLimiter(ctx, 2)
	now := time.Now()

	if ok, _ := rl.allow("general:1.1.1.1", now); !ok {
		t.Fatal("expected first request to pass")
	}
	if ok, _ := rl.allow("general:1.1.1.1", now); !ok {
		t.Fatal("expected second request to pass")
	}
	if ok, retry := rl.allow("general:1.1.1.1", now); ok || retry <= 0 {
		t.Fatalf("expected third request to be rate limited, got ok=%v retry=%v", ok, retry)
	}

	rl.mu.Lock()
	rl.evictLocked(now.Add(rateLimitIdleTTL + time.Second))
	remaining := len(rl.entries)
	rl.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected idle entry to be evicted, got %d remaining", remaining)
	}
}
