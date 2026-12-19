package upstream

import "time"

const (
	maxCacheEntries = 512
	maxCacheBytes   = 8 << 20
)

type cacheEntry[V any] struct {
	value V
	at    time.Time
	size  int
}

type cache[V any] struct {
	entries map[string]cacheEntry[V]
	bytes   int
}

func (c *cache[V]) get(key string) (cacheEntry[V], bool) {
	e, ok := c.entries[key]
	return e, ok
}

func (c *cache[V]) put(key string, value V, size int, at time.Time) {
	size += len(key)
	if old, ok := c.entries[key]; ok {
		c.bytes -= old.size
		delete(c.entries, key)
	}
	if size > maxCacheBytes {
		return
	}
	for len(c.entries) >= maxCacheEntries || c.bytes+size > maxCacheBytes {
		c.evictOldest()
	}
	if c.entries == nil {
		c.entries = map[string]cacheEntry[V]{}
	}
	c.entries[key] = cacheEntry[V]{value: value, at: at, size: size}
	c.bytes += size
}

func (c *cache[V]) evictOldest() {
	var oldest string
	var at time.Time
	first := true
	for key, e := range c.entries {
		if first || e.at.Before(at) {
			oldest, at, first = key, e.at, false
		}
	}
	c.bytes -= c.entries[oldest].size
	delete(c.entries, oldest)
}
