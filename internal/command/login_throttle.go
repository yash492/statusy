package command

import (
	"slices"
	"sync"
	"time"
)

const (
	throttleAttempts = 10
	throttleWindow   = time.Minute
	throttleMaxKeys  = 10_000
)

// loginThrottle limits password attempts per email, in bounded memory.
type loginThrottle struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func newLoginThrottle() *loginThrottle {
	return &loginThrottle{attempts: map[string][]time.Time{}}
}

// allow records an attempt and reports whether it is within the limit.
func (t *loginThrottle) allow(email string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()
	expired := func(at time.Time) bool { return now.Sub(at) >= throttleWindow }

	if _, known := t.attempts[email]; !known && len(t.attempts) >= throttleMaxKeys {
		for k, v := range t.attempts {
			if expired(v[len(v)-1]) {
				delete(t.attempts, k)
			}
		}
		// Still full: drop any one, so that a flood of made-up emails cannot
		// stop real users from signing in.
		for k := range t.attempts {
			if len(t.attempts) < throttleMaxKeys {
				break
			}
			delete(t.attempts, k)
		}
	}

	recent := slices.DeleteFunc(t.attempts[email], expired)
	if len(recent) >= throttleAttempts {
		t.attempts[email] = recent
		return false
	}
	t.attempts[email] = append(recent, now)
	return true
}
