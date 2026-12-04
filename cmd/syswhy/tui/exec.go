package tui

import (
	"fmt"
	"strings"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

func (m Model) viewExec(b *strings.Builder) {
	err := m.startErr
	if err == nil {
		err = m.snap.Err
	}
	m.line(b, fmt.Sprintf("syswhy · trace_exec · %d events · %s", m.snap.Total, status(err, m.snap.State, "tracing")))
	b.WriteByte('\n')
	m.line(b, fmt.Sprintf("%-8s %-16s %s", "PID", "COMM", "ARGS"))

	recent := m.snap.Recent
	for _, e := range recent[max(len(recent)-m.rows(), 0):] {
		args := ""
		if d, ok := e.Data.(model.ExecData); ok {
			args = d.Args
		}
		m.line(b, fmt.Sprintf("%-8d %-16s %s", e.Origin.PID, e.Origin.Comm, args))
	}
}
