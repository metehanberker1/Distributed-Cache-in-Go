package unit

import (
	"sync"
	"testing"
	"time"

	"flashcache/internal/cache"
)

func TestIncrementInt64Concurrent(t *testing.T) {
	c := cache.New(1<<20, 0)
	wg := sync.WaitGroup{}
	n := 100
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func(){ defer wg.Done(); _, _ = c.IncrementInt64("ctr", 1, time.Second) }()
	}
	wg.Wait()
	v, ok := c.Get("ctr")
	if !ok { t.Fatalf("missing ctr") }
	// parse
	var cur int
	for _, b := range v { if b == '-' { continue }; cur = cur*10 + int(b-'0') }
	if string(v)[0] == '-' { cur = -cur }
	if cur != n { t.Fatalf("expected %d got %d", n, cur) }
}
