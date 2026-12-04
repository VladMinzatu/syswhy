package tui

import (
	"fmt"
	"strings"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

const execRow = "%-8s %-16s %-20s %s"

func (m Model) viewExec(b *strings.Builder) {
	err := m.startErr
	if err == nil {
		err = m.snap.Err
	}
	scope := m.scope
	if scope == "" {
		scope = "host"
	}
	m.line(b, fmt.Sprintf("syswhy · trace_exec · %s · %d events · %s", scope, m.snap.Total, status(err, m.snap.State, "tracing")))
	b.WriteByte('\n')
	m.line(b, fmt.Sprintf(execRow, "PID", "COMM", "CONTAINER", "ARGS"))

	names := make(map[model.ContainerID]string, len(m.containersSnap.Containers))
	for _, c := range m.containersSnap.Containers {
		names[c.ID] = c.Name
	}
	recent := m.snap.Recent
	for _, e := range recent[max(len(recent)-m.rows(), 0):] {
		args := ""
		if d, ok := e.Data.(model.ExecData); ok {
			args = d.Args
		}
		m.line(b, fmt.Sprintf(execRow, fmt.Sprint(e.Origin.PID), e.Origin.Comm, containerLabel(e.Origin.Container, names), args))
	}
}

// containerLabel names the container an event came from: "-" for none, its
// name if known, else its short ID (e.g. it has since gone away).
func containerLabel(id *model.ContainerID, names map[model.ContainerID]string) string {
	if id == nil {
		return "-"
	}
	if n, ok := names[*id]; ok {
		return n
	}
	return id.Short()
}
