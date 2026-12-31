// Package fifo provides a simple fixed-size FIFO cache for arbitrary objects.
package fifo

import "sync"

type Cache[K comparable, V any] struct {
	mu    sync.RWMutex
	items map[K]V
	keys  []K
	size  int
	next  int
}

// New creates a cache with up to cap entries.
func New[K comparable, V any](cap int) *Cache[K, V] {
	if cap < 1 {
		cap = 1
	}

	return &Cache[K, V]{items: make(map[K]V), size: cap}
}

func (c *Cache[K, V]) Get(key K) (V, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	val, ok := c.items[key]

	return val, ok
}

// Set stores a value.
func (c *Cache[K, V]) Set(key K, val V) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.items[key]; !ok {
		if len(c.keys) < c.size {
			c.keys = append(c.keys, key)
		} else {
			delete(c.items, c.keys[c.next])
			c.keys[c.next] = key
			c.next = (c.next + 1) % c.size
		}
	}

	c.items[key] = val
}
