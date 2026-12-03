// Package tui is the driving adapter: a Bubble Tea front end for syswhy.
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/VladMinzatu/syswhy/internal/domain"
)

const (
	keepEvents    = 500 // most recent events kept for display
	defaultHeight = 24  // until the first WindowSizeMsg
	chromeLines   = 5   // title, blank, column header, blank, footer
)

// ExecTracer streams process executions on the host. TraceExec calls emit
// for each event until ctx is done or tracing fails.
type ExecTracer interface {
	TraceExec(ctx context.Context, emit func(domain.ExecEvent)) error
}

// execMsg delivers one event; traceDoneMsg reports that tracing stopped.
type (
	execMsg      domain.ExecEvent
	traceDoneMsg struct{ err error }
)

// Model is the root Bubble Tea model: a live list of exec events.
type Model struct {
	ctx    context.Context
	tracer ExecTracer
	events chan domain.ExecEvent // tracer -> UI

	recent  []domain.ExecEvent
	total   int
	stopped bool
	err     error
	width   int
	height  int
}

// New returns the root model. Tracing runs until ctx is done.
func New(ctx context.Context, tracer ExecTracer) Model {
	return Model{
		ctx:    ctx,
		tracer: tracer,
		events: make(chan domain.ExecEvent, 256),
		height: defaultHeight,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.trace(), m.listen())
}

// trace runs the tracer for the program's lifetime, forwarding events to
// the channel that listen reads.
func (m Model) trace() tea.Cmd {
	return func() tea.Msg {
		err := m.tracer.TraceExec(m.ctx, func(e domain.ExecEvent) {
			select {
			case m.events <- e:
			case <-m.ctx.Done():
			}
		})
		return traceDoneMsg{err}
	}
}

// listen waits for the next event.
func (m Model) listen() tea.Cmd {
	return func() tea.Msg {
		select {
		case e := <-m.events:
			return execMsg(e)
		case <-m.ctx.Done():
			return nil
		}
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
	case execMsg:
		m.total++
		m.recent = append(m.recent, domain.ExecEvent(msg))
		if len(m.recent) > keepEvents {
			m.recent = m.recent[len(m.recent)-keepEvents:]
		}
		return m, m.listen()
	case traceDoneMsg:
		m.stopped, m.err = true, msg.err
	}
	return m, nil
}

func (m Model) View() tea.View {
	var b strings.Builder
	status := "tracing"
	switch {
	case m.err != nil:
		status = "stopped: " + m.err.Error()
	case m.stopped:
		status = "stopped"
	}
	fmt.Fprintf(&b, "syswhy · trace_exec · %d events · %s\n\n", m.total, status)
	fmt.Fprintf(&b, "%-8s %-16s %s\n", "PID", "COMM", "ARGS")

	rows := max(m.height-chromeLines, 1)
	shown := m.recent[max(len(m.recent)-rows, 0):]
	for _, e := range shown {
		b.WriteString(m.clip(fmt.Sprintf("%-8d %-16s %s", e.PID, e.Comm, e.Args)))
		b.WriteByte('\n')
	}
	b.WriteString("\nq quit\n")

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// clip truncates line to the terminal width, if known.
func (m Model) clip(line string) string {
	r := []rune(line)
	if m.width > 0 && len(r) > m.width {
		return string(r[:m.width])
	}
	return line
}
