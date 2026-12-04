// Package tui is syswhy's Bubble Tea front end, driving the domain service.
package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
	"github.com/VladMinzatu/syswhy/internal/domain/service"
)

const (
	defaultHeight = 24 // until the first WindowSizeMsg
	chromeLines   = 5  // title, blank, column header, blank, footer
)

// view is which screen is shown; tab cycles through them.
type view int

const (
	containersView view = iota
	execView
	numViews
)

type (
	// containersStartedMsg delivers the container list being watched;
	// containersMsg its latest state.
	containersStartedMsg struct{ list *service.ContainerList }
	containersMsg        service.ContainersSnapshot

	// sessionStartedMsg reports that exec session run started (or why
	// not); sessionMsg delivers its latest state. Messages from runs other
	// than the model's current one are stale.
	sessionStartedMsg struct {
		run     int
		session *service.Session
		err     error
	}
	sessionMsg struct {
		run  int
		snap service.SessionSnapshot
	}
)

// Model is the root Bubble Tea model: the node's containers, and a live
// list of exec events on the host or in a chosen container.
type Model struct {
	ctx context.Context
	svc *service.Service

	view view

	containers     *service.ContainerList
	containersSnap service.ContainersSnapshot
	cursor         int // index into containersSnap.Containers

	run      int    // increments with every exec session started
	scope    string // what the current session traces, for display
	session  *service.Session
	snap     service.SessionSnapshot
	startErr error

	width  int
	height int
}

// New returns the root model. Its watches run until ctx is done.
func New(ctx context.Context, svc *service.Service) Model {
	return Model{ctx: ctx, svc: svc, height: defaultHeight}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.watchContainers, m.startExec(model.HostScope()))
}

func (m Model) watchContainers() tea.Msg {
	return containersStartedMsg{m.svc.WatchContainers(m.ctx)}
}

// traceExec replaces the exec session with one on scope, labelled label.
func (m Model) traceExec(scope model.Scope, label string) (Model, tea.Cmd) {
	if m.session != nil {
		m.session.Stop()
	}
	m.run++
	m.scope, m.session, m.snap, m.startErr = label, nil, service.SessionSnapshot{}, nil
	m.view = execView
	return m, m.startExec(scope)
}

// startExec starts an exec session on scope for the model's current run.
func (m Model) startExec(scope model.Scope) tea.Cmd {
	ctx, svc, run := m.ctx, m.svc, m.run
	return func() tea.Msg {
		s, err := svc.Start(ctx, model.ExecTool, scope)
		return sessionStartedMsg{run, s, err}
	}
}

// nextContainers waits for the list to change past what the model has.
func (m Model) nextContainers() tea.Cmd {
	ctx, l, after := m.ctx, m.containers, m.containersSnap.Version
	return func() tea.Msg {
		snap, err := l.Next(ctx, after)
		if err != nil {
			return nil // ctx done: the program is exiting
		}
		return containersMsg(snap)
	}
}

// nextSession waits for the session to change past what the model has.
func (m Model) nextSession() tea.Cmd {
	ctx, s, run, after := m.ctx, m.session, m.run, m.snap.Version
	return func() tea.Msg {
		snap, err := s.Next(ctx, after)
		if err != nil {
			return nil
		}
		return sessionMsg{run, snap}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case containersStartedMsg:
		m.containers = msg.list
		return m, m.nextContainers()
	case containersMsg:
		m.setContainers(service.ContainersSnapshot(msg))
		if m.containersSnap.State == service.Running {
			return m, m.nextContainers()
		}
	case sessionStartedMsg:
		if msg.run != m.run {
			if msg.session != nil {
				msg.session.Stop() // superseded before it started
			}
			return m, nil
		}
		if msg.err != nil {
			m.startErr = msg.err
			return m, nil
		}
		m.session = msg.session
		return m, m.nextSession()
	case sessionMsg:
		if msg.run != m.run {
			return m, nil
		}
		m.snap = msg.snap
		if m.snap.State == service.Running {
			return m, m.nextSession()
		}
	}
	return m, nil
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		m.view = (m.view + 1) % numViews
		return m, nil
	}
	switch m.view {
	case containersView:
		cs := m.containersSnap.Containers
		switch msg.String() {
		case "up", "k":
			m.cursor = max(m.cursor-1, 0)
		case "down", "j":
			m.cursor = min(m.cursor+1, max(len(cs)-1, 0))
		case "enter":
			if m.cursor < len(cs) {
				c := cs[m.cursor]
				return m.traceExec(model.Scope{Containers: []model.ContainerID{c.ID}}, "container "+c.Name)
			}
		}
	case execView:
		if msg.String() == "h" {
			return m.traceExec(model.HostScope(), "host")
		}
	}
	return m, nil
}

// setContainers takes a new list, keeping the cursor on the same container
// if it's still there.
func (m *Model) setContainers(snap service.ContainersSnapshot) {
	old := m.containersSnap.Containers
	m.containersSnap = snap
	if m.cursor < len(old) {
		for i, c := range snap.Containers {
			if c.ID == old[m.cursor].ID {
				m.cursor = i
				return
			}
		}
	}
	m.cursor = min(m.cursor, max(len(snap.Containers)-1, 0))
}

func (m Model) View() tea.View {
	var b strings.Builder
	switch m.view {
	case containersView:
		m.viewContainers(&b)
		b.WriteByte('\n')
		m.line(&b, "↑/↓ select · enter trace execs · tab switch view · q quit")
	case execView:
		m.viewExec(&b)
		b.WriteByte('\n')
		m.line(&b, "h trace host · tab switch view · q quit")
	}

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// rows is how many list rows fit on screen.
func (m Model) rows() int { return max(m.height-chromeLines, 1) }

// status describes a watch or session, given its error and state.
func status(err error, state service.State, running string) string {
	switch {
	case err != nil:
		return "stopped: " + err.Error()
	case state != service.Running:
		return "stopped"
	}
	return running
}

// line writes s clipped to the terminal width, and a newline.
func (m Model) line(b *strings.Builder, s string) {
	r := []rune(s)
	if m.width > 0 && len(r) > m.width {
		s = string(r[:m.width])
	}
	b.WriteString(s)
	b.WriteByte('\n')
}
