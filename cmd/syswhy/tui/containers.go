package tui

import (
	"fmt"
	"strings"
)

const containerRow = "%-24s %-32s %-12s %s"

func (m Model) viewContainers(b *strings.Builder) {
	snap := m.containersSnap
	m.line(b, fmt.Sprintf("syswhy · containers · %d · %s", len(snap.Containers), status(snap.Err, snap.State, "watching")))
	b.WriteByte('\n')
	m.line(b, fmt.Sprintf(containerRow, "NAME", "IMAGE", "CONTAINER ID", "PID"))
	cs := snap.Containers
	for _, c := range cs[:min(len(cs), m.rows())] {
		m.line(b, fmt.Sprintf(containerRow, c.Name, c.Image, c.ID.Short(), fmt.Sprint(c.PID)))
	}
}
