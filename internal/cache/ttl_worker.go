package cache

import (
	"time"
)

func (c *Cache) StartTTLWorker(interval time.Duration, stopCh <-chan struct{}) {
	if interval <= 0 {
		return
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				c.sweepOnce()
			case <-stopCh:
				return
			}
		}
	}()
}

func (c *Cache) sweepOnce() {
	now := c.now()
	c.mu.Lock()
	for k, e := range c.items {
		if !e.expiresAt.IsZero() && now.After(e.expiresAt) {
			c.deleteLocked(k)
		}
	}
	c.mu.Unlock()
}
