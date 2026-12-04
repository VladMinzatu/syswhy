package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
	"github.com/VladMinzatu/syswhy/internal/domain/service"
	"github.com/VladMinzatu/syswhy/internal/domain/service/servicetest"
)

var execTool = model.Tool{ID: model.ExecTool, Backend: "fake"}

func execEvent(pid int, comm, args string) model.Event {
	return model.Event{
		Tool:   model.ExecTool,
		Origin: model.Origin{PID: pid, Comm: comm},
		Data:   model.ExecData{Args: args},
	}
}

func newModel(t *testing.T, b *servicetest.Backend) Model {
	t.Helper()
	svc, err := service.New(b)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return New(ctx, svc)
}

// idle is a model whose backend emits nothing and never ends.
func idle(t *testing.T) tea.Model {
	return newModel(t, &servicetest.Backend{ToolList: []model.Tool{execTool}})
}

// drive runs cmd and feeds its messages back through Update until no
// command is left.
func drive(m tea.Model, cmd tea.Cmd) tea.Model {
	for cmd != nil {
		m, cmd = m.Update(cmd())
	}
	return m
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
			_, cmd := idle(t).Update(tt.key)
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
	_, cmd := idle(t).Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if cmd != nil {
		t.Fatalf("expected no command, got %T", cmd())
	}
}

// TestFollowsSessionToTheEnd starts the session and follows its snapshots
// until the backend fails.
func TestFollowsSessionToTheEnd(t *testing.T) {
	m := newModel(t, &servicetest.Backend{
		ToolList: []model.Tool{execTool},
		Events:   []model.Event{execEvent(1, "ls", "ls -l"), execEvent(2, "cat", "cat /etc/hosts")},
		Err:      errors.New("no debugfs"),
	})
	v := drive(m, m.Init()).View()
	for _, want := range []string{"trace_exec", "2 events", "stopped: no debugfs", "ls -l", "cat /etc/hosts", "q quit"} {
		if !strings.Contains(v.Content, want) {
			t.Errorf("view missing %q:\n%s", want, v.Content)
		}
	}
	if !v.AltScreen {
		t.Error("view should use the alternate screen")
	}
}

func TestStartErrorIsShown(t *testing.T) {
	m := newModel(t, &servicetest.Backend{}) // provides no exec tool
	content := drive(m, m.Init()).View().Content
	if !strings.Contains(content, `stopped: unknown tool "exec"`) {
		t.Errorf("expected start error:\n%s", content)
	}
}

func TestNextStopsWithContext(t *testing.T) {
	svc, err := service.New(&servicetest.Backend{ToolList: []model.Tool{execTool}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var m tea.Model = New(ctx, svc)
	m, cmd := m.Update(m.Init()())
	cancel()
	if msg := cmd(); msg != nil {
		t.Fatalf("expected nil after cancel, got %+v", msg)
	}
}

func TestRunningSessionShowsTracing(t *testing.T) {
	m, _ := idle(t).Update(snapshotMsg{State: service.Running, Total: 1, Recent: []model.Event{execEvent(42, "ls", "ls /tmp")}})
	content := m.View().Content
	for _, want := range []string{"1 events", "tracing", "42", "ls /tmp"} {
		if !strings.Contains(content, want) {
			t.Errorf("view missing %q:\n%s", want, content)
		}
	}
}

func TestViewFitsHeightShowingNewest(t *testing.T) {
	m, _ := idle(t).Update(tea.WindowSizeMsg{Width: 80, Height: chromeLines + 3})
	var snap snapshotMsg
	for i := range 10 {
		snap.Recent = append(snap.Recent, execEvent(1000+i, "c", ""))
	}
	m, _ = m.Update(snap)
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
	m, _ := idle(t).Update(tea.WindowSizeMsg{Width: 30, Height: 20})
	m, _ = m.Update(snapshotMsg{Recent: []model.Event{execEvent(1, "sh", strings.Repeat("x", 100))}})
	for _, line := range strings.Split(m.View().Content, "\n") {
		if strings.Contains(line, "xxx") && len([]rune(line)) != 30 {
			t.Errorf("args line not clipped to width 30: %q", line)
		}
	}
}
