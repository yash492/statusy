package command

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

const (
	pendingLifetime = 5 * time.Minute
	pendingMaxKeys  = 10_000
)

// pendingStore holds sign-ins half way through, in bounded memory.
type pendingStore[T any] struct {
	mu      sync.Mutex
	entries map[string]pendingEntry[T]
}

type pendingEntry[T any] struct {
	value    T
	expires  time.Time
	attempts int
}

func newPendingStore[T any]() *pendingStore[T] {
	return &pendingStore[T]{entries: map[string]pendingEntry[T]{}}
}

// randomToken is 32 random bytes.
func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails
	return base64.RawURLEncoding.EncodeToString(b)
}

func (s *pendingStore[T]) put(key string, value T) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if _, known := s.entries[key]; !known && len(s.entries) >= pendingMaxKeys {
		for k, e := range s.entries {
			if now.After(e.expires) {
				delete(s.entries, k)
			}
		}
		for len(s.entries) >= pendingMaxKeys {
			var oldestKey string
			var oldestExpiry time.Time
			for k, e := range s.entries {
				if oldestKey == "" || e.expires.Before(oldestExpiry) {
					oldestKey, oldestExpiry = k, e.expires
				}
			}
			delete(s.entries, oldestKey)
		}
	}
	s.entries[key] = pendingEntry[T]{value: value, expires: now.Add(pendingLifetime)}
}

// take returns the value and forgets it, so it can be used once.
func (s *pendingStore[T]) take(key string) (T, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[key]
	delete(s.entries, key)
	if !ok || time.Now().After(e.expires) {
		var none T
		return none, false
	}
	return e.value, true
}

// attempt returns the value while it has had fewer than limit attempts.
func (s *pendingStore[T]) attempt(key string, limit int) (T, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[key]
	if !ok || time.Now().After(e.expires) || e.attempts >= limit {
		delete(s.entries, key)
		var none T
		return none, false
	}
	e.attempts++
	s.entries[key] = e
	return e.value, true
}

func (s *pendingStore[T]) delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, key)
}
