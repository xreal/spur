package ingest

import (
	"hash/maphash"
	"sync"
)

const cacheShards = 64

// Cache is a bounded, sharded map for the hot path. Each shard keeps a
// young and an old generation: when the young one fills up it becomes the
// old one and the previous old one is dropped, so memory stays bounded and
// entries in use survive by being promoted on read. That approximates LRU
// with two map operations and no per-entry bookkeeping.
type Cache[K comparable, V any] struct {
	seed   maphash.Seed
	shards [cacheShards]cacheShard[K, V]
}

type cacheShard[K comparable, V any] struct {
	mu         sync.Mutex
	young, old map[K]V
	limit      int
	_          [40]byte // keep neighbouring shards' locks off one cache line
}

// NewCache holds at most about 2 x capacity entries.
func NewCache[K comparable, V any](capacity int) *Cache[K, V] {
	c := &Cache[K, V]{seed: maphash.MakeSeed()}
	limit := max(capacity/cacheShards, 16)
	for i := range c.shards {
		c.shards[i] = cacheShard[K, V]{young: make(map[K]V), old: make(map[K]V), limit: limit}
	}

	return c
}

func (c *Cache[K, V]) shard(key K) *cacheShard[K, V] {
	return &c.shards[maphash.Comparable(c.seed, key)%cacheShards]
}

func (c *Cache[K, V]) Get(key K) (V, bool) {
	s := c.shard(key)
	s.mu.Lock()
	defer s.mu.Unlock()

	if value, ok := s.young[key]; ok {
		return value, true
	}
	value, ok := s.old[key]
	if ok {
		s.put(key, value)
	}

	return value, ok
}

func (c *Cache[K, V]) Put(key K, value V) {
	s := c.shard(key)
	s.mu.Lock()
	s.put(key, value)
	s.mu.Unlock()
}

// Add stores key and reports whether it was absent, so a set of recently
// seen ids needs one lock round trip per check.
func (c *Cache[K, V]) Add(key K, value V) bool {
	s := c.shard(key)
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.young[key]; ok {
		return false
	}
	_, seen := s.old[key]
	s.put(key, value)

	return !seen
}

func (c *Cache[K, V]) Delete(key K) {
	s := c.shard(key)
	s.mu.Lock()
	delete(s.young, key)
	delete(s.old, key)
	s.mu.Unlock()
}

func (s *cacheShard[K, V]) put(key K, value V) {
	if len(s.young) >= s.limit {
		s.old, s.young = s.young, make(map[K]V, s.limit)
	}
	s.young[key] = value
}
