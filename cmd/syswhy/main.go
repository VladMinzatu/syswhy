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
	// Container discovery and gadgets share IG's collections, so gadgets can
	// target the containers the UI lists.
	collections := ig.NewCollections()
	defer collections.Close()
	svc, err := service.New(ig.NewContainers(collections), ig.New(io.Discard, collections))
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(tui.New(ctx, svc)).Run()
	return err
}
