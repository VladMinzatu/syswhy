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

var (
	execTool = model.Tool{ID: model.ExecTool, Backend: "fake"}
	tab      = tea.KeyPressMsg{Code: tea.KeyTab}
)

func execEvent(pid int, comm, args string) model.Event {
	return model.Event{
		Tool:   model.ExecTool,
		Origin: model.Origin{PID: pid, Comm: comm},
		Data:   model.ExecData{Args: args},
	}
}

func newModel(t *testing.T, src *servicetest.ContainerSource, b *servicetest.Backend) Model {
	t.Helper()
	svc, err := service.New(src, b)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return New(ctx, svc)
}

// idle is a model whose fakes report nothing and never end.
func idle(t *testing.T) tea.Model {
	return newModel(t, &servicetest.ContainerSource{}, &servicetest.Backend{ToolList: []model.Tool{execTool}})
}

// drive runs cmd, feeding its messages back through Update (expanding
// batches) until no command is left. The fakes must end, or it blocks.
func drive(m tea.Model, cmd tea.Cmd) tea.Model {
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		cmd, queue = queue[0], queue[1:]
		if cmd == nil {
			continue
		}
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			queue = append(queue, batch...)
			continue
		}
		var next tea.Cmd
		m, next = m.Update(msg)
		queue = append(queue, next)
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

func TestTabCyclesViews(t *testing.T) {
	m := idle(t)
	for _, want := range []string{"containers", "trace_exec", "containers"} {
		if !strings.Contains(m.View().Content, "syswhy · "+want) {
			t.Errorf("expected %s view:\n%s", want, m.View().Content)
		}
		m, _ = m.Update(tab)
	}
}

// TestFollowsWatchAndSession starts both, follows them until their fakes
// end, and checks both views.
func TestFollowsWatchAndSession(t *testing.T) {
	m := newModel(t,
		&servicetest.ContainerSource{
			Changes: []model.ContainerChange{
				{Container: model.Container{ID: "0123456789abcdef", Name: "web", Image: "nginx:1.29", PID: 4242}},
				{Container: model.Container{ID: "fedcba9876543210", Name: "db", Image: "postgres:18", PID: 77}},
			},
			Err: errors.New("docker gone"),
		},
		&servicetest.Backend{
			ToolList: []model.Tool{execTool},
			Events:   []model.Event{execEvent(1, "ls", "ls -l"), execEvent(2, "cat", "cat /etc/hosts")},
			Err:      errors.New("no debugfs"),
		})
	var tm tea.Model = drive(m, m.Init())

	v := tm.View()
	for _, want := range []string{"containers · 2 · stopped: docker gone", "web", "nginx:1.29", "0123456789ab ", "4242", "db", "tab switch view", "q quit"} {
		if !strings.Contains(v.Content, want) {
			t.Errorf("containers view missing %q:\n%s", want, v.Content)
		}
	}
	if strings.Index(v.Content, "db") > strings.Index(v.Content, "web") {
		t.Errorf("containers not sorted by name:\n%s", v.Content)
	}
	if !v.AltScreen {
		t.Error("view should use the alternate screen")
	}

	tm, _ = tm.Update(tab)
	content := tm.View().Content
	for _, want := range []string{"trace_exec", "2 events", "stopped: no debugfs", "ls -l", "cat /etc/hosts"} {
		if !strings.Contains(content, want) {
			t.Errorf("exec view missing %q:\n%s", want, content)
		}
	}
}

func TestStartErrorIsShown(t *testing.T) {
	m := newModel(t, &servicetest.ContainerSource{Err: errors.New("x")}, &servicetest.Backend{}) // no exec tool
	tm, _ := drive(m, m.Init()).Update(tab)
	if content := tm.View().Content; !strings.Contains(content, `stopped: unknown tool "exec"`) {
		t.Errorf("expected start error:\n%s", content)
	}
}

func TestNextStopsWithContext(t *testing.T) {
	svc, err := service.New(&servicetest.ContainerSource{}, &servicetest.Backend{ToolList: []model.Tool{execTool}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var m tea.Model = New(ctx, svc)
	m, nextContainers := m.Update(m.(Model).watchContainers())
	_, nextSession := m.Update(m.(Model).startExec())
	cancel()
	if msg := nextContainers(); msg != nil {
		t.Errorf("containers: expected nil after cancel, got %+v", msg)
	}
	if msg := nextSession(); msg != nil {
		t.Errorf("session: expected nil after cancel, got %+v", msg)
	}
}

func TestContainersFitHeight(t *testing.T) {
	m, _ := idle(t).Update(tea.WindowSizeMsg{Width: 120, Height: chromeLines + 2})
	var snap containersMsg
	for i := range 5 {
		snap.Containers = append(snap.Containers, model.Container{Name: fmt.Sprintf("c%d", i)})
	}
	m, _ = m.Update(snap)
	content := m.View().Content
	if got := strings.Count(content, "\n"); got != chromeLines+2 {
		t.Errorf("view has %d lines, want %d:\n%s", got, chromeLines+2, content)
	}
	if !strings.Contains(content, "c1") || strings.Contains(content, "c2") {
		t.Errorf("expected the first 2 containers only:\n%s", content)
	}
}

func TestRunningSessionShowsTracing(t *testing.T) {
	m, _ := idle(t).Update(tab)
	m, _ = m.Update(sessionMsg{State: service.Running, Total: 1, Recent: []model.Event{execEvent(42, "ls", "ls /tmp")}})
	content := m.View().Content
	for _, want := range []string{"1 events", "tracing", "42", "ls /tmp"} {
		if !strings.Contains(content, want) {
			t.Errorf("view missing %q:\n%s", want, content)
		}
	}
}

func TestExecFitsHeightShowingNewest(t *testing.T) {
	m, _ := idle(t).Update(tea.WindowSizeMsg{Width: 80, Height: chromeLines + 3})
	m, _ = m.Update(tab)
	var snap sessionMsg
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
	m, _ = m.Update(tab)
	m, _ = m.Update(sessionMsg{Recent: []model.Event{execEvent(1, "sh", strings.Repeat("x", 100))}})
	for _, line := range strings.Split(m.View().Content, "\n") {
		if len([]rune(line)) > 30 {
			t.Errorf("line not clipped to width 30: %q", line)
		}
	}
}
