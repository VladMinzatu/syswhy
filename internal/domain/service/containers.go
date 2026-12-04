package service

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// ContainerSource reports the node's containers.
type ContainerSource interface {
	// Watch calls fn (never concurrently) with a change adding each existing
	// container, then with each change, until ctx is done or watching fails.
	Watch(ctx context.Context, fn func(model.ContainerChange)) error
}

// ContainersSnapshot is the container list at one point in time.
type ContainersSnapshot struct {
	State      State
	Err        error
	Containers []model.Container // by name, then ID
	Version    uint64            // grows with every change
}

// ContainerList is the live list of the node's containers.
type ContainerList struct {
	mu     sync.Mutex
	state  State
	err    error
	byID   map[model.ContainerID]model.Container
	notify notifier
}

func watchContainers(ctx context.Context, src ContainerSource) *ContainerList {
	l := &ContainerList{byID: make(map[model.ContainerID]model.Container), notify: newNotifier()}
	go func() {
		err := src.Watch(ctx, l.apply)
		l.finish(err, ctx.Err() != nil)
	}()
	return l
}

// Snapshot returns the current list.
func (l *ContainerList) Snapshot() ContainersSnapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.snapshotLocked()
}

// Next waits for a snapshot newer than version after, and returns it. Once
// watching has ended, it returns the final snapshot immediately.
func (l *ContainerList) Next(ctx context.Context, after uint64) (ContainersSnapshot, error) {
	return next(ctx, &l.mu, &l.notify, after, func() bool { return l.state != Running }, l.snapshotLocked)
}

func (l *ContainerList) apply(c model.ContainerChange) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.state != Running {
		return
	}
	if c.Removed {
		if _, ok := l.byID[c.Container.ID]; !ok {
			return
		}
		delete(l.byID, c.Container.ID)
	} else {
		l.byID[c.Container.ID] = c.Container
	}
	l.notify.bump()
}

func (l *ContainerList) finish(err error, cancelled bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.state, l.err = endState(err, cancelled), endErr(err)
	l.notify.bump()
}

func (l *ContainerList) snapshotLocked() ContainersSnapshot {
	cs := make([]model.Container, 0, len(l.byID))
	for _, c := range l.byID {
		cs = append(cs, c)
	}
	slices.SortFunc(cs, func(a, b model.Container) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return ContainersSnapshot{State: l.state, Err: l.err, Containers: cs, Version: l.notify.version}
}
