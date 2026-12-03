package main

import (
	"context"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/VladMinzatu/syswhy/internal/adapters/ig"
	"github.com/VladMinzatu/syswhy/internal/adapters/tui"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// IG's logs would garble the TUI; tracing errors reach the UI anyway.
	tracer := ig.New(io.Discard)
	if _, err := tea.NewProgram(tui.New(ctx, tracer)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "syswhy:", err)
		os.Exit(1)
	}
}
