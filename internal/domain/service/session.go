package service

import (
	"context"
	"errors"
	"sync"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// State is the lifecycle state of a session or watch.
type State int

const (
	Running State = iota
	Stopped       // ended normally: stopped, cancelled, or the work finished
	Failed        // ended with an error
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

// endState says how work that returned err ended. Errors while cancelled
// don't count as failures.
func endState(err error, cancelled bool) State {
	if err != nil && !cancelled {
		return Failed
	}
	return Stopped
}

// endErr drops plain cancellation errors.
func endErr(err error) error {
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

// SessionSnapshot is a session's state at one point in time.
type SessionSnapshot struct {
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

	mu     sync.Mutex
	state  State
	err    error
	events []model.Event // ring buffer; oldest at head once full
	head   int
	total  int
	notify notifier
}

func startSession(ctx context.Context, b Backend, tool model.Tool, scope model.Scope, capacity int) *Session {
	ctx, cancel := context.WithCancel(ctx)
	s := &Session{
		Tool:   tool,
		Scope:  scope,
		cancel: cancel,
		events: make([]model.Event, 0, capacity),
		notify: newNotifier(),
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
func (s *Session) Snapshot() SessionSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// Next waits for a snapshot newer than version after, and returns it. Once
// the session has ended there are no more changes, so Next returns the final
// snapshot immediately.
func (s *Session) Next(ctx context.Context, after uint64) (SessionSnapshot, error) {
	return next(ctx, &s.mu, &s.notify, after, func() bool { return s.state != Running }, s.snapshotLocked)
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
	s.notify.bump()
}

func (s *Session) finish(err error, cancelled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state, s.err = endState(err, cancelled), endErr(err)
	s.notify.bump()
}

func (s *Session) snapshotLocked() SessionSnapshot {
	recent := make([]model.Event, 0, len(s.events))
	recent = append(recent, s.events[s.head:]...)
	recent = append(recent, s.events[:s.head]...)
	return SessionSnapshot{State: s.state, Err: s.err, Total: s.total, Recent: recent, Version: s.notify.version}
}
