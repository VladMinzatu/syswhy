package ig

import (
	"context"
	"sync"
	"time"

	containercollection "github.com/inspektor-gadget/inspektor-gadget/pkg/container-collection"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// Containers reports the host's Docker containers from IG's container
// collection (service.ContainerSource).
type Containers struct {
	collections *Collections
}

// NewContainers returns a container source over collections.
func NewContainers(c *Collections) *Containers { return &Containers{collections: c} }

// Watch reports existing containers, then changes, until ctx is done.
func (c *Containers) Watch(ctx context.Context, fn func(model.ContainerChange)) error {
	cc, _, err := c.collections.get()
	if err != nil {
		return err
	}
	// IG publishes each event on its own goroutine and waits for subscribers
	// before the container starts: queue events to keep fn sequential
	// without blocking container start.
	var q queue[model.ContainerChange]
	key := new(byte)
	existing := cc.Subscribe(key, containercollection.ContainerSelector{}, func(ev containercollection.PubSubEvent) {
		switch ev.Type {
		case containercollection.EventTypeAddContainer:
			q.push(model.ContainerChange{Container: toContainer(ev.Container)})
		case containercollection.EventTypeRemoveContainer:
			q.push(model.ContainerChange{Container: toContainer(ev.Container), Removed: true})
		}
	})
	defer cc.Unsubscribe(key)

	for _, ct := range existing {
		fn(model.ContainerChange{Container: toContainer(ct)})
	}
	for {
		select {
		case <-q.ready():
			for _, ch := range q.drain() {
				fn(ch)
			}
		case <-ctx.Done():
			return nil
		}
	}
}

func toContainer(c *containercollection.Container) model.Container {
	rt := c.Runtime
	var started time.Time
	if rt.ContainerStartedAt != 0 {
		started = time.Unix(0, int64(rt.ContainerStartedAt))
	}
	return model.Container{
		ID:        model.ContainerID(rt.ContainerID),
		Name:      rt.ContainerName,
		Image:     rt.ContainerImageName,
		Runtime:   string(rt.RuntimeName),
		PID:       int(rt.ContainerPID),
		StartedAt: started,
	}
}

// queue is an unbounded FIFO whose push never blocks.
type queue[T any] struct {
	mu     sync.Mutex
	items  []T
	signal chan struct{} // holds a token while items is non-empty
}

func (q *queue[T]) push(v T) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = append(q.items, v)
	select {
	case q.signalLocked() <- struct{}{}:
	default:
	}
}

// ready is readable when items may be waiting.
func (q *queue[T]) ready() <-chan struct{} {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.signalLocked()
}

// drain removes and returns all items, oldest first.
func (q *queue[T]) drain() []T {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := q.items
	q.items = nil
	return items
}

func (q *queue[T]) signalLocked() chan struct{} {
	if q.signal == nil {
		q.signal = make(chan struct{}, 1)
	}
	return q.signal
}
