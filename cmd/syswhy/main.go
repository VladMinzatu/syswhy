package main

import (
	"context"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/VladMinzatu/syswhy/cmd/syswhy/tui"
	"github.com/VladMinzatu/syswhy/internal/adapters/ig"
	"github.com/VladMinzatu/syswhy/internal/domain/service"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "syswhy:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// IG's logs would garble the TUI; errors reach the UI anyway.
	tracer := ig.New(io.Discard)
	containers := ig.NewContainers()
	defer containers.Close()
	svc, err := service.New(containers, tracer)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(tui.New(ctx, svc)).Run()
	return err
}
