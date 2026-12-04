package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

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
	for _, want := range []string{"trace_exec · host", "2 events", "stopped: no debugfs", "ls -l", "cat /etc/hosts"} {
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

// TestNextReturnsAfterCancel checks the follow-up commands don't outlive the
// program: once ctx is done they return, with nothing or a final state (the
// fakes end with ctx too, so either may win).
func TestNextReturnsAfterCancel(t *testing.T) {
	svc, err := service.New(&servicetest.ContainerSource{}, &servicetest.Backend{ToolList: []model.Tool{execTool}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var m tea.Model = New(ctx, svc)
	m, nextContainers := m.Update(m.(Model).watchContainers())
	_, nextSession := m.Update(m.(Model).startExec(model.HostScope())())
	cancel()
	if msg, ok := nextContainers().(containersMsg); ok && msg.State == service.Running {
		t.Errorf("containers: got running state after cancel: %+v", msg)
	}
	if msg, ok := nextSession().(sessionMsg); ok && msg.snap.State == service.Running {
		t.Errorf("session: got running state after cancel: %+v", msg)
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
	m, _ = m.Update(sessionMsg{snap: service.SessionSnapshot{State: service.Running, Total: 1, Recent: []model.Event{execEvent(42, "ls", "ls /tmp")}}})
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
		snap.snap.Recent = append(snap.snap.Recent, execEvent(1000+i, "c", ""))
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
	m, _ = m.Update(sessionMsg{snap: service.SessionSnapshot{Recent: []model.Event{execEvent(1, "sh", strings.Repeat("x", 100))}}})
	for _, line := range strings.Split(m.View().Content, "\n") {
		if len([]rune(line)) > 30 {
			t.Errorf("line not clipped to width 30: %q", line)
		}
	}
}

var (
	up    = tea.KeyPressMsg{Code: tea.KeyUp}
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	hKey  = tea.KeyPressMsg{Code: 'h', Text: "h"}
)

func containers(names ...string) containersMsg {
	var snap containersMsg
	for _, n := range names {
		snap.Containers = append(snap.Containers, model.Container{ID: model.ContainerID("id-" + n), Name: n})
	}
	return snap
}

// cursorOn reports the container name the cursor is on, from the view.
func cursorOn(t *testing.T, m tea.Model) string {
	t.Helper()
	for _, line := range strings.Split(m.View().Content, "\n") {
		if strings.HasPrefix(line, "> ") {
			return strings.Fields(line)[1]
		}
	}
	t.Fatalf("no cursor in view:\n%s", m.View().Content)
	return ""
}

func TestCursorMovesWithinList(t *testing.T) {
	m, _ := idle(t).Update(containers("a", "b", "c"))
	for _, step := range []struct {
		key  tea.KeyPressMsg
		want string
	}{{up, "a"}, {down, "b"}, {down, "c"}, {down, "c"}, {up, "b"}} {
		m, _ = m.Update(step.key)
		if got := cursorOn(t, m); got != step.want {
			t.Fatalf("after %s: cursor on %s, want %s", step.key, got, step.want)
		}
	}
}

func TestCursorFollowsContainerAcrossUpdates(t *testing.T) {
	m, _ := idle(t).Update(containers("b", "c"))
	m, _ = m.Update(down) // on c
	m, _ = m.Update(containers("a", "b", "c"))
	if got := cursorOn(t, m); got != "c" {
		t.Errorf("cursor on %s, want c", got)
	}
	m, _ = m.Update(containers("a")) // c gone: clamp
	if got := cursorOn(t, m); got != "a" {
		t.Errorf("cursor on %s, want a", got)
	}
}

func TestContainersScrollToCursor(t *testing.T) {
	m, _ := idle(t).Update(tea.WindowSizeMsg{Width: 120, Height: chromeLines + 2})
	m, _ = m.Update(containers("a", "b", "c", "d"))
	for range 3 {
		m, _ = m.Update(down)
	}
	content := m.View().Content
	if !strings.Contains(content, "> d") || !strings.Contains(content, "  c") || strings.Contains(content, "  b") {
		t.Errorf("expected c and d shown, cursor on d:\n%s", content)
	}
}

// started runs cmd, expecting it to start an exec session.
func started(t *testing.T, cmd tea.Cmd) sessionStartedMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a command starting a session")
	}
	msg, ok := cmd().(sessionStartedMsg)
	if !ok || msg.err != nil {
		t.Fatalf("expected a started session, got %+v", msg)
	}
	return msg
}

func TestEnterTracesSelectedContainer(t *testing.T) {
	m, _ := idle(t).Update(containers("db", "web"))
	m, _ = m.Update(down)
	m, cmd := m.Update(enter)
	msg := started(t, cmd)
	if want := (model.Scope{Containers: []model.ContainerID{"id-web"}}); len(msg.session.Scope.Containers) != 1 || msg.session.Scope.Containers[0] != want.Containers[0] {
		t.Errorf("scope = %+v, want %+v", msg.session.Scope, want)
	}
	m, _ = m.Update(msg)
	if content := m.View().Content; !strings.Contains(content, "trace_exec · container web") {
		t.Errorf("expected the exec view on web:\n%s", content)
	}
}

func TestEnterWithNoContainersDoesNothing(t *testing.T) {
	if _, cmd := idle(t).Update(enter); cmd != nil {
		t.Errorf("expected no command, got %T", cmd())
	}
}

func TestHTracesHost(t *testing.T) {
	m, _ := idle(t).Update(containers("web"))
	m, cmd := m.Update(enter)
	m, _ = m.Update(started(t, cmd))
	m, cmd = m.Update(hKey)
	msg := started(t, cmd)
	if !msg.session.Scope.Host {
		t.Errorf("scope = %+v, want host", msg.session.Scope)
	}
	m, _ = m.Update(msg)
	if content := m.View().Content; !strings.Contains(content, "trace_exec · host") {
		t.Errorf("expected the exec view on host:\n%s", content)
	}
}

func TestReplacedSessionIsStoppedAndIgnored(t *testing.T) {
	m, _ := idle(t).Update(containers("web"))
	first := started(t, m.(Model).startExec(model.HostScope()))
	m, _ = m.Update(first) // run 0: current
	m, cmd := m.Update(enter)
	second := started(t, cmd)

	// The first session was stopped when replaced.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if snap, err := first.session.Next(ctx, first.session.Snapshot().Version); err != nil || snap.State != service.Stopped {
		t.Fatalf("first session: %v / %v, want stopped", snap.State, err)
	}
	// Its late messages don't touch the view.
	m, cmd = m.Update(sessionMsg{run: first.run, snap: service.SessionSnapshot{Total: 99}})
	if cmd != nil || strings.Contains(m.View().Content, "99 events") {
		t.Errorf("stale session message applied:\n%s", m.View().Content)
	}
	// A session started for a superseded run is stopped on arrival.
	m, _ = m.Update(hKey) // run 2
	m, _ = m.Update(second)
	if snap, err := second.session.Next(ctx, second.session.Snapshot().Version); err != nil || snap.State != service.Stopped {
		t.Fatalf("superseded session: %v / %v, want stopped", snap.State, err)
	}
}

func TestExecShowsContainerNames(t *testing.T) {
	web, gone := model.ContainerID("id-web"), model.ContainerID("0123456789abcdef")
	in := func(id *model.ContainerID, args string) model.Event {
		e := execEvent(1, "sh", args)
		e.Origin.Container = id
		return e
	}
	m, _ := idle(t).Update(containers("web"))
	m, _ = m.Update(tab)
	m, _ = m.Update(sessionMsg{snap: service.SessionSnapshot{Recent: []model.Event{
		in(&web, "in-web"), in(&gone, "in-gone"), in(nil, "on-host"),
	}}})
	content := m.View().Content
	for _, want := range []string{"web ", "0123456789ab ", "- "} {
		if !strings.Contains(content, want) {
			t.Errorf("view missing %q:\n%s", want, content)
		}
	}
}
