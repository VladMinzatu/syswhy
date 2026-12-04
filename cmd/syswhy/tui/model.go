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

	// sessionStartedMsg reports the exec session started (or why not);
	// sessionMsg delivers its latest state.
	sessionStartedMsg struct {
		session *service.Session
		err     error
	}
	sessionMsg service.SessionSnapshot
)

// Model is the root Bubble Tea model: the node's containers, and a live
// list of exec events on the host.
type Model struct {
	ctx context.Context
	svc *service.Service

	view view

	containers     *service.ContainerList
	containersSnap service.ContainersSnapshot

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
	return tea.Batch(m.watchContainers, m.startExec)
}

func (m Model) watchContainers() tea.Msg {
	return containersStartedMsg{m.svc.WatchContainers(m.ctx)}
}

// startExec runs exec tracing on the whole host.
func (m Model) startExec() tea.Msg {
	s, err := m.svc.Start(m.ctx, model.ExecTool, model.HostScope())
	return sessionStartedMsg{s, err}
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
	ctx, s, after := m.ctx, m.session, m.snap.Version
	return func() tea.Msg {
		snap, err := s.Next(ctx, after)
		if err != nil {
			return nil
		}
		return sessionMsg(snap)
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "tab":
			m.view = (m.view + 1) % numViews
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case containersStartedMsg:
		m.containers = msg.list
		return m, m.nextContainers()
	case containersMsg:
		m.containersSnap = service.ContainersSnapshot(msg)
		if m.containersSnap.State == service.Running {
			return m, m.nextContainers()
		}
	case sessionStartedMsg:
		if msg.err != nil {
			m.startErr = msg.err
			return m, nil
		}
		m.session = msg.session
		return m, m.nextSession()
	case sessionMsg:
		m.snap = service.SessionSnapshot(msg)
		if m.snap.State == service.Running {
			return m, m.nextSession()
		}
	}
	return m, nil
}

func (m Model) View() tea.View {
	var b strings.Builder
	switch m.view {
	case containersView:
		m.viewContainers(&b)
	case execView:
		m.viewExec(&b)
	}
	b.WriteString("\ntab switch view · q quit\n")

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
