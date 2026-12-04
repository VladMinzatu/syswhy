package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
	"github.com/VladMinzatu/syswhy/internal/domain/service/servicetest"
)

var noContainers = &servicetest.ContainerSource{}

var execTool = model.Tool{ID: model.ExecTool, Title: "exec", Backend: "fake"}

func pids(events ...int) []model.Event {
	var out []model.Event
	for _, pid := range events {
		out = append(out, model.Event{Origin: model.Origin{PID: pid}})
	}
	return out
}

// await calls Next until done(snapshot) holds, failing after a timeout.
func await(t *testing.T, s *Session, done func(SessionSnapshot) bool) SessionSnapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var version uint64
	for {
		snap, err := s.Next(ctx, version)
		if err != nil {
			t.Fatalf("waiting for session: %v (last: %+v)", err, s.Snapshot())
		}
		if done(snap) {
			return snap
		}
		version = snap.Version
	}
}

func start(t *testing.T, b *servicetest.Backend) *Session {
	t.Helper()
	svc, err := New(noContainers, b)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s, err := svc.Start(ctx, execTool.ID, model.HostScope())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewRejectsDuplicateTools(t *testing.T) {
	a := &servicetest.Backend{ToolList: []model.Tool{execTool}}
	b := &servicetest.Backend{ToolList: []model.Tool{execTool}}
	if _, err := New(noContainers, a, b); err == nil {
		t.Fatal("expected an error for a tool provided twice")
	}
}

func TestToolsListsAllBackends(t *testing.T) {
	other := model.Tool{ID: "open"}
	svc, err := New(noContainers, &servicetest.Backend{ToolList: []model.Tool{execTool}}, &servicetest.Backend{ToolList: []model.Tool{other}})
	if err != nil {
		t.Fatal(err)
	}
	got := svc.Tools()
	if len(got) != 2 || got[0].ID != execTool.ID || got[1].ID != other.ID {
		t.Fatalf("Tools() = %+v", got)
	}
}

func TestStartRejectsUnknownToolAndBadScope(t *testing.T) {
	svc, err := New(noContainers, &servicetest.Backend{ToolList: []model.Tool{execTool}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := svc.Start(ctx, "nope", model.HostScope()); err == nil {
		t.Error("expected an error for an unknown tool")
	}
	if _, err := svc.Start(ctx, execTool.ID, model.Scope{}); err == nil {
		t.Error("expected an error for an empty scope")
	}
}

func TestSessionCollectsEventsStampedWithTool(t *testing.T) {
	s := start(t, &servicetest.Backend{ToolList: []model.Tool{execTool}, Events: pids(1, 2, 3)})
	snap := await(t, s, func(s SessionSnapshot) bool { return s.Total == 3 })
	if snap.State != Running {
		t.Errorf("state = %v, want running", snap.State)
	}
	for i, e := range snap.Recent {
		if e.Origin.PID != i+1 || e.Tool != execTool.ID {
			t.Errorf("Recent[%d] = %+v", i, e)
		}
	}
}

func TestSessionKeepsNewestEvents(t *testing.T) {
	b := &servicetest.Backend{Events: pids(1, 2, 3, 4, 5), Err: errors.New("done")}
	s := startSession(context.Background(), b, execTool, model.HostScope(), 3)
	snap := await(t, s, func(s SessionSnapshot) bool { return s.State != Running })
	if snap.Total != 5 {
		t.Errorf("Total = %d, want 5", snap.Total)
	}
	var got []int
	for _, e := range snap.Recent {
		got = append(got, e.Origin.PID)
	}
	if len(got) != 3 || got[0] != 3 || got[1] != 4 || got[2] != 5 {
		t.Errorf("Recent PIDs = %v, want [3 4 5]", got)
	}
}

func TestSessionFailsWithBackendError(t *testing.T) {
	boom := errors.New("no debugfs")
	s := start(t, &servicetest.Backend{ToolList: []model.Tool{execTool}, Err: boom})
	snap := await(t, s, func(s SessionSnapshot) bool { return s.State != Running })
	if snap.State != Failed || !errors.Is(snap.Err, boom) {
		t.Errorf("got %v / %v, want failed / %v", snap.State, snap.Err, boom)
	}
}

func TestStopEndsSessionCleanly(t *testing.T) {
	s := start(t, &servicetest.Backend{ToolList: []model.Tool{execTool}})
	s.Stop()
	snap := await(t, s, func(s SessionSnapshot) bool { return s.State != Running })
	if snap.State != Stopped || snap.Err != nil {
		t.Errorf("got %v / %v, want stopped / nil", snap.State, snap.Err)
	}
	// Ended: Next returns at once, even for the current version.
	if again, err := s.Next(context.Background(), snap.Version); err != nil || again.Version != snap.Version {
		t.Errorf("Next after end = %+v, %v", again, err)
	}
}

func TestNextWaitsForChangeOrContext(t *testing.T) {
	s := start(t, &servicetest.Backend{ToolList: []model.Tool{execTool}})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := s.Next(ctx, s.Snapshot().Version); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Next with no change = %v, want deadline exceeded", err)
	}
}
