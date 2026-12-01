package auth

import (
	"sync"
	"time"
)

type pendingEntry[T any] struct {
	value     T
	expiresAt time.Time
}

// pendingMap holds short-lived single-use values. It is bounded because
// unauthenticated requests fill it.
type pendingMap[T any] struct {
	mu      sync.Mutex
	entries map[string]pendingEntry[T]
	limit   int
	ttl     time.Duration
}

func newPendingMap[T any](limit int, ttl time.Duration) *pendingMap[T] {
	return &pendingMap[T]{
		entries: make(map[string]pendingEntry[T]),
		limit:   limit,
		ttl:     ttl,
	}
}

// put stores value under key. It reports false when the map is full.
func (m *pendingMap[T]) put(key string, value T) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	if len(m.entries) >= m.limit {
		for k, e := range m.entries {
			if !now.Before(e.expiresAt) {
				delete(m.entries, k)
			}
		}
		if len(m.entries) >= m.limit {
			return false
		}
	}
	m.entries[key] = pendingEntry[T]{value: value, expiresAt: now.Add(m.ttl)}
	return true
}

// take removes and returns the value under key, if it has not expired.
func (m *pendingMap[T]) take(key string) (T, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	e, ok := m.entries[key]
	delete(m.entries, key)
	if !ok || !time.Now().Before(e.expiresAt) {
		var zero T
		return zero, false
	}
	return e.value, true
}

// peek returns the value under key without removing it, if it has not expired.
func (m *pendingMap[T]) peek(key string) (T, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	e, ok := m.entries[key]
	if !ok || !time.Now().Before(e.expiresAt) {
		delete(m.entries, key)
		var zero T
		return zero, false
	}
	return e.value, true
}
