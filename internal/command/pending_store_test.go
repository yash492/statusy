package command

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPendingStoreEvictsEarliestExpiring(t *testing.T) {
	store := newPendingStore[string]()
	now := time.Now()
	for i := range pendingMaxKeys {
		store.entries[fmt.Sprintf("k%d", i)] = pendingEntry[string]{
			value:   fmt.Sprintf("v%d", i),
			expires: now.Add(time.Duration(i+1) * time.Minute),
		}
	}
	// Make a specific non-first key expire earliest while still unexpired.
	earliestKey := "k42"
	store.entries[earliestKey] = pendingEntry[string]{
		value:   "earliest",
		expires: now.Add(10 * time.Second),
	}

	store.put("newest", "val")

	assert.Len(t, store.entries, pendingMaxKeys)
	_, hasEarliest := store.entries[earliestKey]
	assert.False(t, hasEarliest, "expected earliest-expiring entry to be evicted")
	v, ok := store.take("newest")
	assert.True(t, ok)
	assert.Equal(t, "val", v)

	// Expired entries are removed before any unexpired entry.
	store.put("after-take", "v")
	expiredKey := "k99"
	store.entries[expiredKey] = pendingEntry[string]{
		value:   "expired",
		expires: now.Add(-time.Second),
	}
	store.entries["k0"] = pendingEntry[string]{
		value:   "soon",
		expires: now.Add(30 * time.Second),
	}
	store.put("another", "v2")
	_, hasExpired := store.entries[expiredKey]
	assert.False(t, hasExpired)
	_, hasSoon := store.entries["k0"]
	assert.True(t, hasSoon)
}
