package tui

import (
	"fmt"
	"strings"
)

const containerRow = "%s %-24s %-32s %-12s %s"

func (m Model) viewContainers(b *strings.Builder) {
	snap := m.containersSnap
	m.line(b, fmt.Sprintf("syswhy · containers · %d · %s", len(snap.Containers), status(snap.Err, snap.State, "watching")))
	b.WriteByte('\n')
	m.line(b, fmt.Sprintf(containerRow, " ", "NAME", "IMAGE", "CONTAINER ID", "PID"))

	// Scroll so the cursor stays on screen.
	cs := snap.Containers
	first := max(m.cursor-m.rows()+1, 0)
	for i := first; i < min(len(cs), first+m.rows()); i++ {
		c, mark := cs[i], " "
		if i == m.cursor {
			mark = ">"
		}
		m.line(b, fmt.Sprintf(containerRow, mark, c.Name, c.Image, c.ID.Short(), fmt.Sprint(c.PID)))
	}
}
