package service

import (
	"context"
	"errors"
	"sync"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// State is a session's lifecycle state.
type State int

const (
	Running State = iota
	Stopped       // ended normally: stopped, cancelled, or the tool finished
	Failed        // the tool returned an error
)

func (s State) String() string {
	switch s {
	case Running:
		return "running"
	case Stopped:
		return "stopped"
	case Failed:
		return "failed"
	}
	return "unknown"
}

// Snapshot is a session's state at one point in time.
type Snapshot struct {
	State   State
	Err     error         // set if Failed; may also be set if Stopped
	Total   int           // events received so far
	Recent  []model.Event // newest last; at most the session's capacity
	Version uint64        // grows with every change
}

// Session is one tool running on one scope. It keeps the newest events and
// never blocks the tool on its consumers: they call Next to get the latest
// snapshot after a change.
type Session struct {
	Tool  model.Tool
	Scope model.Scope

	cancel context.CancelFunc

	mu      sync.Mutex
	state   State
	err     error
	events  []model.Event // ring buffer; oldest at head once full
	head    int
	total   int
	version uint64
	changed chan struct{} // closed and replaced on every change
}

func startSession(ctx context.Context, b Backend, tool model.Tool, scope model.Scope, capacity int) *Session {
	ctx, cancel := context.WithCancel(ctx)
	s := &Session{
		Tool:    tool,
		Scope:   scope,
		cancel:  cancel,
		events:  make([]model.Event, 0, capacity),
		changed: make(chan struct{}),
	}
	go func() {
		err := b.Run(ctx, tool.ID, scope, s.emit)
		s.finish(err, ctx.Err() != nil)
		cancel()
	}()
	return s
}

// Stop asks the tool to stop. The session ends once the backend returns;
// Next reports it.
func (s *Session) Stop() { s.cancel() }

// Snapshot returns the current state.
func (s *Session) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// Next waits for a snapshot newer than version after, and returns it. Once
// the session has ended there are no more changes, so Next returns the final
// snapshot immediately.
func (s *Session) Next(ctx context.Context, after uint64) (Snapshot, error) {
	for {
		s.mu.Lock()
		if s.version > after || s.state != Running {
			defer s.mu.Unlock()
			return s.snapshotLocked(), nil
		}
		changed := s.changed
		s.mu.Unlock()

		select {
		case <-changed:
		case <-ctx.Done():
			return Snapshot{}, ctx.Err()
		}
	}
}

func (s *Session) emit(e model.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != Running {
		return // a backend emitting after Run returned
	}
	e.Tool = s.Tool.ID
	if len(s.events) < cap(s.events) {
		s.events = append(s.events, e)
	} else {
		s.events[s.head] = e
		s.head = (s.head + 1) % len(s.events)
	}
	s.total++
	s.changedLocked()
}

// finish records how the backend ended. Errors while cancelled are kept but
// don't count as failures; plain cancellation errors are dropped.
func (s *Session) finish(err error, cancelled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = Stopped
	if err != nil && !cancelled {
		s.state = Failed
	}
	if !errors.Is(err, context.Canceled) {
		s.err = err
	}
	s.changedLocked()
}

func (s *Session) changedLocked() {
	s.version++
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *Session) snapshotLocked() Snapshot {
	recent := make([]model.Event, 0, len(s.events))
	recent = append(recent, s.events[s.head:]...)
	recent = append(recent, s.events[:s.head]...)
	return Snapshot{State: s.state, Err: s.err, Total: s.total, Recent: recent, Version: s.version}
}
