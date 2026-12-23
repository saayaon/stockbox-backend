// Package cache holds small in-process caches.
package cache

import (
	"context"
	"sync"
	"time"
)

type entry[V any] struct {
	value     V
	fetchedAt time.Time
}

// TTL caches the result of load for a short time. It is per instance: a write made
// through this instance invalidates its entry at once, while a change made by another
// instance shows up within the TTL. It is safe for concurrent use.
type TTL[K comparable, V any] struct {
	mu    sync.Mutex
	ttl   time.Duration
	now   func() time.Time
	load  func(ctx context.Context, key K) (V, error)
	items map[K]entry[V]
}

// NewTTL returns a cache that keeps values for ttl and fills misses with load.
func NewTTL[K comparable, V any](ttl time.Duration, now func() time.Time,
	load func(ctx context.Context, key K) (V, error)) *TTL[K, V] {
	return &TTL[K, V]{ttl: ttl, now: now, load: load, items: map[K]entry[V]{}}
}

// Get returns the cached value, loading it when it is missing or stale.
func (c *TTL[K, V]) Get(ctx context.Context, key K) (V, error) {
	c.mu.Lock()
	e, ok := c.items[key]
	c.mu.Unlock()
	if ok && c.now().Sub(e.fetchedAt) < c.ttl {
		return e.value, nil
	}
	v, err := c.load(ctx, key)
	if err != nil {
		var zero V
		return zero, err
	}
	c.mu.Lock()
	c.items[key] = entry[V]{value: v, fetchedAt: c.now()}
	c.mu.Unlock()
	return v, nil
}

// Invalidate drops the entry for key.
func (c *TTL[K, V]) Invalidate(key K) {
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}
