package cache_test

import (
	"testing"
	"time"

	"flashcache/internal/cache"
)

func TestSetGetDelete(t *testing.T) {
	c := cache.New(1<<20, 0)
	if err := c.Set("k", []byte("v"), 0); err != nil { t.Fatalf("set: %v", err) }
	if v, ok := c.Get("k"); !ok || string(v) != "v" { t.Fatalf("get mismatch: %v %q", ok, v) }
	if !c.Delete("k") { t.Fatalf("delete returned false") }
	if _, ok := c.Get("k"); ok { t.Fatalf("expected miss after delete") }
}

func TestTTLExpiration(t *testing.T) {
	c := cache.New(1<<20, 0)
	if err := c.Set("k", []byte("v"), 50*time.Millisecond); err != nil { t.Fatalf("set: %v", err) }
	if _, ok := c.Get("k"); !ok { t.Fatalf("expected hit before expiry") }
	time.Sleep(70 * time.Millisecond)
	if _, ok := c.Get("k"); ok { t.Fatalf("expected miss after expiry") }
}

func TestLRUEviction(t *testing.T) {
	// max 100 bytes, push >90 bytes then ensure eviction to <=80 bytes
	c := cache.New(100, 0)
	must := func(k string, sz int) { if err := c.Set(k, make([]byte, sz), 0); err != nil { t.Fatalf("set %s: %v", k, err) } }
	must("a", 40)
	must("b", 40)
	// touch a to make it MRU
	if _, ok := c.Get("a"); !ok { t.Fatalf("expected hit for a") }
	// Add c to trigger eviction; threshold 90, target 80
	must("c", 40)
	st := c.Stats()
	if st.MemoryUsedBytes > 80 {
		t.Fatalf("expected memory <=80 after eviction, got %d", st.MemoryUsedBytes)
	}
	// LRU (b) should be more likely evicted than a
}
