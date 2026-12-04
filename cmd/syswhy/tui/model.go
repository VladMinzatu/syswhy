// Package tui is syswhy's Bubble Tea front end, driving the domain service.
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
	"github.com/VladMinzatu/syswhy/internal/domain/service"
)

const (
	defaultHeight = 24 // until the first WindowSizeMsg
	chromeLines   = 5  // title, blank, column header, blank, footer
)

// startedMsg reports the session started (or why not); snapshotMsg
// delivers its latest state.
type (
	startedMsg struct {
		session *service.Session
		err     error
	}
	snapshotMsg service.Snapshot
)

// Model is the root Bubble Tea model: a live list of exec events.
type Model struct {
	ctx context.Context
	svc *service.Service

	session  *service.Session
	snap     service.Snapshot
	startErr error
	width    int
	height   int
}

// New returns the root model. Its session runs until ctx is done.
func New(ctx context.Context, svc *service.Service) Model {
	return Model{ctx: ctx, svc: svc, height: defaultHeight}
}

func (m Model) Init() tea.Cmd {
	return m.start
}

// start runs exec tracing on the whole host.
func (m Model) start() tea.Msg {
	s, err := m.svc.Start(m.ctx, model.ExecTool, model.HostScope())
	return startedMsg{s, err}
}

// next waits for the session to change past what the model has shown.
func (m Model) next() tea.Cmd {
	ctx, s, after := m.ctx, m.session, m.snap.Version
	return func() tea.Msg {
		snap, err := s.Next(ctx, after)
		if err != nil {
			return nil // ctx done: the program is exiting
		}
		return snapshotMsg(snap)
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case startedMsg:
		if msg.err != nil {
			m.startErr = msg.err
			return m, nil
		}
		m.session = msg.session
		return m, m.next()
	case snapshotMsg:
		m.snap = service.Snapshot(msg)
		if m.snap.State == service.Running {
			return m, m.next()
		}
	}
	return m, nil
}

func (m Model) View() tea.View {
	var b strings.Builder
	fmt.Fprintf(&b, "syswhy · trace_exec · %d events · %s\n\n", m.snap.Total, m.status())
	fmt.Fprintf(&b, "%-8s %-16s %s\n", "PID", "COMM", "ARGS")

	rows := max(m.height-chromeLines, 1)
	recent := m.snap.Recent
	for _, e := range recent[max(len(recent)-rows, 0):] {
		args := ""
		if d, ok := e.Data.(model.ExecData); ok {
			args = d.Args
		}
		b.WriteString(m.clip(fmt.Sprintf("%-8d %-16s %s", e.Origin.PID, e.Origin.Comm, args)))
		b.WriteByte('\n')
	}
	b.WriteString("\nq quit\n")

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

func (m Model) status() string {
	err := m.startErr
	if err == nil {
		err = m.snap.Err
	}
	switch {
	case err != nil:
		return "stopped: " + err.Error()
	case m.snap.State != service.Running:
		return "stopped"
	}
	return "tracing"
}

// clip truncates line to the terminal width, if known.
func (m Model) clip(line string) string {
	r := []rune(line)
	if m.width > 0 && len(r) > m.width {
		return string(r[:m.width])
	}
	return line
}
