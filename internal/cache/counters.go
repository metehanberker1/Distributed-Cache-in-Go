package cache

import (
	"sync"
	"time"
)

type keyLocks struct {
	mu   sync.Mutex
	m    map[string]*sync.Mutex
}

func (kl *keyLocks) lock(key string) func() {
	kl.mu.Lock()
	l, ok := kl.m[key]
	if !ok { l = &sync.Mutex{}; if kl.m == nil { kl.m = map[string]*sync.Mutex{} }; kl.m[key] = l }
	kl.mu.Unlock()
	l.Lock()
	return func(){ l.Unlock() }
}

// IncrementInt64 atomically increments a numeric value stored as ASCII bytes for the given key.
// It serializes per-key updates so concurrent callers on the same process are race-free.
func (c *Cache) IncrementInt64(key string, delta int64, ttl time.Duration) (int64, error) {
	unlock := c.klocks.lock(key)
	defer unlock()
	// parse current
	var cur int64
	if v, ok := c.Get(key); ok && len(v) > 0 {
		for _, b := range v { if b == '-' { continue }; cur = cur*10 + int64(b-'0') }
		if len(v) > 0 && v[0] == '-' { cur = -cur }
	}
	cur += delta
	// encode
	buf := []byte{}
	if cur == 0 {
		buf = []byte{'0'}
	} else {
		t := cur
		neg := t < 0
		if neg { t = -t }
		d := []byte{}
		for t > 0 { d = append([]byte{byte('0'+t%10)}, d...); t/=10 }
		if neg { d = append([]byte{'-'}, d...) }
		buf = d
	}
	if err := c.Set(key, buf, ttl); err != nil { return 0, err }
	return cur, nil
}
