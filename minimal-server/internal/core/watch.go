package core

import (
	"slices"
	"sync"
)

// WatchHub wakes SyncService.Watch streams after commits that change synced state.
type WatchHub struct {
	mu   sync.Mutex
	subs []chan struct{}
}

// Subscribe returns a channel that receives a wakeup signal after synced-state
// commits, and a function that unsubscribes. Pending wakeups are coalesced.
func (h *WatchHub) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	h.subs = append(h.subs, ch)
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		h.subs = slices.DeleteFunc(h.subs, func(c chan struct{}) bool { return c == ch })
		h.mu.Unlock()
	}
}

// Notify wakes all active subscribers without blocking.
func (h *WatchHub) Notify() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ch := range h.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
