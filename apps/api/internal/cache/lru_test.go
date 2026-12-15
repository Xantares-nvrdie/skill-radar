package cache

import (
	"testing"
	"time"
)

func TestLRUEvictionAndExpiration(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	c := NewLRU[int](2, 5*time.Minute)
	c.now = func() time.Time { return now }

	c.Set("a", 1)
	c.Set("b", 2)
	if v, ok := c.Get("a"); !ok || v != 1 {
		t.Fatalf("expected a=1, got %v, %v", v, ok)
	}
	// Adding c should evict b (least recently used) while keeping a.
	c.Set("c", 3)
	if _, ok := c.Get("b"); ok {
		t.Fatal("expected b to be evicted")
	}
	if v, ok := c.Get("a"); !ok || v != 1 {
		t.Fatalf("expected a=1 to stay, got %v, %v", v, ok)
	}

	// Advancing clock past TTL expires entries.
	now = now.Add(6 * time.Minute)
	if _, ok := c.Get("a"); ok {
		t.Fatal("expected a to expire after TTL")
	}
}
