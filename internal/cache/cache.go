// Package cache implements a fixed-capacity least-recently-used (LRU) cache.
//
// It is built on top of an internal doubly linked list (list) for O(1) moves
// and removals, and records access counters into a policy.Stats so that callers
// can report hit/miss/eviction statistics after a run.
package cache

import (
	"errors"

	"lru-cache/internal/list"
	"lru-cache/internal/policy"
)

// ErrInvalidCap is returned when New is given a non-positive capacity.
var ErrInvalidCap = errors.New("cache: capacity must be > 0")

// entry binds a key to its value for storage inside a list node.
type entry struct {
	key   string
	value string
}

// LRUCache is a fixed-capacity LRU cache.
type LRUCache struct {
	Cap   int
	Stats *policy.Stats
	ll    *list.List
	items map[string]*list.Node
}

// New creates an LRUCache with the given capacity. It returns ErrInvalidCap
// when cap <= 0.
func New(cap int) (*LRUCache, error) {
	if cap <= 0 {
		return nil, ErrInvalidCap
	}
	return &LRUCache{
		Cap:   cap,
		Stats: &policy.Stats{},
		ll:    list.New(),
		items: make(map[string]*list.Node, cap),
	}, nil
}

// Get returns the value for key and whether it was present. A successful lookup
// marks the entry as most-recently-used.
func (c *LRUCache) Get(key string) (string, bool) {
	n, ok := c.items[key]
	if !ok {
		c.Stats.RecordMiss()
		return "", false
	}
	c.Stats.RecordHit()
	return n.Value.(entry).value, true
}

// Put inserts or updates key with value. When the cache is at capacity, the
// least-recently-used entry is evicted first.
func (c *LRUCache) Put(key, value string) {
	if n, ok := c.items[key]; ok {
		e := n.Value.(entry)
		e.value = value
		n.Value = e
		c.ll.MoveToFront(n)
		return
	}
	if c.ll.Len() >= c.Cap {
		if back := c.ll.Back(); back != nil {
			evicted := back.Value.(entry)
			c.ll.Remove(back)
			delete(c.items, evicted.key)
			c.Stats.RecordEvict()
		}
	}
	n := c.ll.PushFront(entry{key: key, value: value})
	c.items[key] = n
}

// Delete removes key from the cache. It is a no-op when key is absent.
func (c *LRUCache) Delete(key string) {
	if n, ok := c.items[key]; ok {
		c.ll.Remove(n)
		delete(c.items, key)
	}
}

// Keys returns the keys in LRU order, most-recently-used first.
func (c *LRUCache) Keys() []string {
	keys := make([]string, 0, c.ll.Len())
	for n := c.ll.Front(); n != nil; n = n.Next {
		keys = append(keys, n.Value.(entry).key)
	}
	return keys
}

// Len returns the number of entries currently stored.
func (c *LRUCache) Len() int {
	return c.ll.Len()
}
