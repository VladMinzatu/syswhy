package service

import (
	"context"
	"sync"
)

// notifier versions a piece of state and wakes waiters when it changes.
// Its owner guards it with its own mutex.
type notifier struct {
	version uint64
	changed chan struct{} // closed and replaced on every change
}

func newNotifier() notifier { return notifier{changed: make(chan struct{})} }

// bump records a change. Call with the owner's mutex held.
func (n *notifier) bump() {
	n.version++
	close(n.changed)
	n.changed = make(chan struct{})
}

// next waits until n's version exceeds after, or ended() holds, then returns
// snap(). ended and snap are called with mu held.
func next[S any](ctx context.Context, mu *sync.Mutex, n *notifier, after uint64, ended func() bool, snap func() S) (S, error) {
	for {
		mu.Lock()
		if n.version > after || ended() {
			s := snap()
			mu.Unlock()
			return s, nil
		}
		changed := n.changed
		mu.Unlock()

		select {
		case <-changed:
		case <-ctx.Done():
			var zero S
			return zero, ctx.Err()
		}
	}
}
