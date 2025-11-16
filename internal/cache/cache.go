package cache

import (
	"container/list"
	"errors"
	"sync"
	"time"
)

type Entry struct {
	key        string
	value      []byte
	expiresAt  time.Time
	lruElement *list.Element
	sizeBytes  int
}

type Stats struct {
	HitCount              uint64
	MissCount             uint64
	EvictionCount         uint64
	MemoryUsedBytes       uint64
	MemoryMaxBytes        uint64
	KeysCount             uint64
	ForwardedRequestsCount uint64
}

type Cache struct {
	mu           sync.RWMutex
	items        map[string]*Entry
	lru          *list.List // front = most recent
	maxBytes     uint64
	usedBytes    uint64
	stats        Stats
	defaultTTL   time.Duration
	maxValueBytes uint64 // 0 = unlimited
	klocks       keyLocks
}

var (
	errTooLarge    = errors.New("value too large for cache")
	errCapacityFull = errors.New("cache capacity full")
)

func New(maxBytes uint64, defaultTTL time.Duration) *Cache {
	return &Cache{items: make(map[string]*Entry), lru: list.New(), maxBytes: maxBytes, usedBytes: 0, stats: Stats{MemoryMaxBytes: maxBytes}, defaultTTL: defaultTTL}
}

func (c *Cache) SetMaxValueBytes(n uint64) { c.mu.Lock(); c.maxValueBytes = n; c.mu.Unlock() }

func (c *Cache) now() time.Time { return time.Now() }

func (c *Cache) Get(key string) ([]byte, bool) {
	c.mu.Lock(); defer c.mu.Unlock()
	if e, ok := c.items[key]; ok {
		if !e.expiresAt.IsZero() && c.now().After(e.expiresAt) { c.deleteLocked(key); c.stats.MissCount++; return nil, false }
		c.lru.MoveToFront(e.lruElement); c.stats.HitCount++; return append([]byte(nil), e.value...), true
	}
	c.stats.MissCount++; return nil, false
}

func (c *Cache) Set(key string, value []byte, ttl time.Duration) error {
	c.mu.Lock(); defer c.mu.Unlock()
	var expires time.Time
	if ttl > 0 { expires = c.now().Add(ttl) }
	newSize := len(value)
	if c.maxValueBytes > 0 && uint64(newSize) > c.maxValueBytes { return errTooLarge }
	if uint64(newSize) > c.maxBytes { return errTooLarge }
	if e, ok := c.items[key]; ok {
		c.usedBytes -= uint64(e.sizeBytes)
		e.value = append(e.value[:0], value...)
		e.sizeBytes = newSize
		e.expiresAt = expires
		c.usedBytes += uint64(newSize)
		c.lru.MoveToFront(e.lruElement)
	} else {
		e := &Entry{key: key, value: append([]byte(nil), value...), expiresAt: expires, sizeBytes: newSize}
		e.lruElement = c.lru.PushFront(e)
		c.items[key] = e
		c.usedBytes += uint64(newSize)
		c.stats.KeysCount = uint64(len(c.items))
	}
	c.stats.MemoryUsedBytes = c.usedBytes
	c.evictIfNeeded()
	if c.usedBytes > c.maxBytes { return errCapacityFull }
	return nil
}

func (c *Cache) Delete(key string) bool { c.mu.Lock(); defer c.mu.Unlock(); return c.deleteLocked(key) }

func (c *Cache) deleteLocked(key string) bool {
	if e, ok := c.items[key]; ok { c.lru.Remove(e.lruElement); delete(c.items, key); c.usedBytes -= uint64(e.sizeBytes); c.stats.KeysCount = uint64(len(c.items)); c.stats.MemoryUsedBytes = c.usedBytes; return true }
	return false
}

// Evict when at or above 90% until <= 80% of capacity
func (c *Cache) evictIfNeeded() {
	threshold := (c.maxBytes * 90) / 100
	target := (c.maxBytes * 80) / 100
	for c.usedBytes > threshold {
		back := c.lru.Back(); if back == nil { break }
		e := back.Value.(*Entry)
		c.lru.Remove(back)
		delete(c.items, e.key)
		c.usedBytes -= uint64(e.sizeBytes)
		c.stats.EvictionCount++
		c.stats.KeysCount = uint64(len(c.items))
		c.stats.MemoryUsedBytes = c.usedBytes
		if c.usedBytes <= target { break }
	}
}

func (c *Cache) Stats() Stats { c.mu.RLock(); defer c.mu.RUnlock(); return c.stats }

func (c *Cache) MaxValueBytes() uint64 { c.mu.RLock(); defer c.mu.RUnlock(); return c.maxValueBytes }
