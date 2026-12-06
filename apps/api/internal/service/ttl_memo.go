package service

import (
	"sync"
	"time"
)

// ttlMemo keeps successful lookups for a short time in this process. Test
// branch only (Vercel + Spanner latency test): every sign-in request re-read
// static configuration with a strong read, about half its round trips.
type ttlMemo[K comparable, V any] struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[K]ttlEntry[V]
}

type ttlEntry[V any] struct {
	value   V
	expires time.Time
}

func newTTLMemo[K comparable, V any](ttl time.Duration) *ttlMemo[K, V] {
	return &ttlMemo[K, V]{ttl: ttl, entries: map[K]ttlEntry[V]{}}
}

func (m *ttlMemo[K, V]) get(key K, now time.Time) (V, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok || now.After(e.expires) {
		var zero V
		return zero, false
	}
	return e.value, true
}

func (m *ttlMemo[K, V]) put(key K, value V, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.entries) > 4096 {
		clear(m.entries)
	}
	m.entries[key] = ttlEntry[V]{value: value, expires: now.Add(m.ttl)}
}
