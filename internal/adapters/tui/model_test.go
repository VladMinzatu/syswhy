package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/VladMinzatu/syswhy/internal/app/apptest"
	"github.com/VladMinzatu/syswhy/internal/domain"
)

func newModel(t *testing.T, tracer apptest.ExecTracer) Model {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return New(ctx, tracer)
}

func TestQuitKeys(t *testing.T) {
	tests := []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{"q", tea.KeyPressMsg{Code: 'q', Text: "q"}},
		{"ctrl+c", tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, cmd := newModel(t, apptest.ExecTracer{}).Update(tt.key)
			if cmd == nil {
				t.Fatal("expected a command")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatalf("expected tea.QuitMsg")
			}
		})
	}
}

func TestOtherKeysDoNotQuit(t *testing.T) {
	_, cmd := newModel(t, apptest.ExecTracer{}).Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if cmd != nil {
		t.Fatalf("expected no command, got %T", cmd())
	}
}

// TestTraceDeliversEvents runs the commands Init starts: trace forwards the
// tracer's events, listen delivers them one at a time.
func TestTraceDeliversEvents(t *testing.T) {
	want := []domain.ExecEvent{{PID: 1, Comm: "ls"}, {PID: 2, Comm: "cat"}}
	boom := errors.New("boom")
	m := newModel(t, apptest.ExecTracer{Events: want, Err: boom})

	done, ok := m.trace()().(traceDoneMsg)
	if !ok || !errors.Is(done.err, boom) {
		t.Fatalf("expected traceDoneMsg with the tracer's error, got %+v", done)
	}
	for _, w := range want {
		if got := m.listen()(); got != execMsg(w) {
			t.Fatalf("got %+v, want %+v", got, w)
		}
	}
}

func TestListenStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if msg := New(ctx, apptest.ExecTracer{}).listen()(); msg != nil {
		t.Fatalf("expected nil after cancel, got %+v", msg)
	}
}

func TestEventsAreShownAndListenContinues(t *testing.T) {
	var m tea.Model = newModel(t, apptest.ExecTracer{})
	m, cmd := m.Update(execMsg{PID: 42, Comm: "ls", Args: "ls -l /tmp"})
	if cmd == nil {
		t.Fatal("expected listen to be re-armed")
	}
	v := m.View()
	for _, want := range []string{"trace_exec", "1 events", "tracing", "42", "ls -l /tmp", "q quit"} {
		if !strings.Contains(v.Content, want) {
			t.Errorf("view missing %q:\n%s", want, v.Content)
		}
	}
	if !v.AltScreen {
		t.Error("view should use the alternate screen")
	}
}

func TestViewFitsHeightShowingNewest(t *testing.T) {
	var m tea.Model = newModel(t, apptest.ExecTracer{})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: chromeLines + 3})
	for i := range 10 {
		m, _ = m.Update(execMsg{PID: 1000 + i, Comm: "c"})
	}
	content := m.View().Content
	if got := strings.Count(content, "\n"); got != chromeLines+3 {
		t.Errorf("view has %d lines, want %d:\n%s", got, chromeLines+3, content)
	}
	for i := range 10 {
		shown := strings.Contains(content, fmt.Sprint(1000+i))
		if shown != (i >= 7) {
			t.Errorf("PID %d shown=%v:\n%s", 1000+i, shown, content)
		}
	}
}

func TestLinesClippedToWidth(t *testing.T) {
	var m tea.Model = newModel(t, apptest.ExecTracer{})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 30, Height: 20})
	m, _ = m.Update(execMsg{PID: 1, Comm: "sh", Args: strings.Repeat("x", 100)})
	for _, line := range strings.Split(m.View().Content, "\n") {
		if strings.Contains(line, "xxx") && len([]rune(line)) != 30 {
			t.Errorf("args line not clipped to width 30: %q", line)
		}
	}
}

func TestStoppedStatus(t *testing.T) {
	var m tea.Model = newModel(t, apptest.ExecTracer{})
	m, _ = m.Update(traceDoneMsg{err: errors.New("no debugfs")})
	if !strings.Contains(m.View().Content, "stopped: no debugfs") {
		t.Errorf("expected error status:\n%s", m.View().Content)
	}
}
