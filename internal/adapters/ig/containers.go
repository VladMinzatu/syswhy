package ig

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/cilium/ebpf/rlimit"

	containercollection "github.com/inspektor-gadget/inspektor-gadget/pkg/container-collection"
	runtimeclient "github.com/inspektor-gadget/inspektor-gadget/pkg/container-utils/runtime-client"
	containerutilstypes "github.com/inspektor-gadget/inspektor-gadget/pkg/container-utils/types"
	igtypes "github.com/inspektor-gadget/inspektor-gadget/pkg/types"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/utils/host"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// Containers discovers the host's Docker containers through IG's container
// collection (service.ContainerSource). Existing containers come from the
// Docker API; new ones are detected by watching the OCI runtime (runc) with
// fanotify, which needs CAP_SYS_ADMIN and the host's root at HOST_ROOT.
//
// The collection is created on first use and shared by every Watch, so that
// gadgets can later target the same containers the UI lists.
type Containers struct {
	once sync.Once
	cc   containercollection.ContainerCollection
	err  error
}

// NewContainers returns a container source. Call Close when done.
func NewContainers() *Containers { return &Containers{} }

func (c *Containers) init() error {
	c.once.Do(func() { c.err = c.initialize() })
	return c.err
}

func (c *Containers) initialize() error {
	if err := host.Init(host.Config{}); err != nil {
		return fmt.Errorf("initializing IG host access: %w", err)
	}
	if err := rlimit.RemoveMemlock(); err != nil {
		return fmt.Errorf("removing memlock rlimit: %w", err)
	}
	socket := filepath.Join(host.HostRoot, runtimeclient.DockerDefaultSocketPath)
	if _, err := os.Stat(socket); err != nil {
		return fmt.Errorf("docker socket: %w", err)
	}
	runtimes := []*containerutilstypes.RuntimeConfig{{Name: igtypes.RuntimeNameDocker, SocketPath: socket}}

	// The options localmanager uses, minus Kubernetes and the tracer
	// collection (added when gadgets target containers).
	err := c.cc.Initialize(
		containercollection.WithPubSub(),
		containercollection.WithOCIConfigEnrichment(),
		containercollection.WithCgroupEnrichment(),
		containercollection.WithLinuxNamespaceEnrichment(),
		containercollection.WithMultipleContainerRuntimesEnrichment(runtimes),
		containercollection.WithProcEnrichment(),
		containercollection.WithContainerFanotifyEbpf(),
	)
	if err != nil {
		return fmt.Errorf("initializing container collection: %w", err)
	}
	return nil
}

var errClosed = errors.New("container source closed")

// Close releases the collection, if it was created. Watch fails afterwards.
func (c *Containers) Close() {
	created := false
	c.once.Do(func() { c.err = errClosed })
	if c.err == nil {
		created = true
		c.err = errClosed
	}
	if created {
		c.cc.Close()
	}
}

// Watch reports existing containers, then changes, until ctx is done.
func (c *Containers) Watch(ctx context.Context, fn func(model.ContainerChange)) error {
	if err := c.init(); err != nil {
		return err
	}
	// IG publishes each event on its own goroutine and waits for subscribers
	// before the container starts: queue events to keep fn sequential
	// without blocking container start.
	var q queue[model.ContainerChange]
	key := new(byte)
	existing := c.cc.Subscribe(key, containercollection.ContainerSelector{}, func(ev containercollection.PubSubEvent) {
		switch ev.Type {
		case containercollection.EventTypeAddContainer:
			q.push(model.ContainerChange{Container: toContainer(ev.Container)})
		case containercollection.EventTypeRemoveContainer:
			q.push(model.ContainerChange{Container: toContainer(ev.Container), Removed: true})
		}
	})
	defer c.cc.Unsubscribe(key)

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
