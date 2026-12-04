// Package service is syswhy's domain service layer, used by front ends (the
// TUI, later an API). It runs tools through backends as sessions and keeps
// their state. It defines the ports it consumes; adapters implement them.
package service

import (
	"context"
	"fmt"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// Backend runs tools, e.g. IG gadgets.
type Backend interface {
	// Tools lists the tools the backend can run.
	Tools() []model.Tool
	// Run runs tool on scope, calling emit (never concurrently) for each
	// event, until ctx is done or the tool fails.
	Run(ctx context.Context, tool model.ToolID, scope model.Scope, emit func(model.Event)) error
}

// keepEvents is how many of the newest events a session keeps.
const keepEvents = 500

// Service runs tools through the backend providing each, and watches the
// node's containers.
type Service struct {
	containers ContainerSource
	tools      []model.Tool
	byID       map[model.ToolID]entry
}

type entry struct {
	tool    model.Tool
	backend Backend
}

// New returns a service over a container source and backends. Tool IDs
// must be unique across backends.
func New(containers ContainerSource, backends ...Backend) (*Service, error) {
	s := &Service{containers: containers, byID: make(map[model.ToolID]entry)}
	for _, b := range backends {
		for _, t := range b.Tools() {
			if _, dup := s.byID[t.ID]; dup {
				return nil, fmt.Errorf("tool %q provided by more than one backend", t.ID)
			}
			s.byID[t.ID] = entry{t, b}
			s.tools = append(s.tools, t)
		}
	}
	return s, nil
}

// Tools lists every tool, in backend order.
func (s *Service) Tools() []model.Tool {
	return append([]model.Tool(nil), s.tools...)
}

// Start runs tool on scope in the background, until ctx is done, the
// session is stopped, or the tool fails.
func (s *Service) Start(ctx context.Context, tool model.ToolID, scope model.Scope) (*Session, error) {
	e, ok := s.byID[tool]
	if !ok {
		return nil, fmt.Errorf("unknown tool %q", tool)
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	return startSession(ctx, e.backend, e.tool, scope, keepEvents), nil
}

// WatchContainers starts following the node's containers, until ctx is done
// or the source fails.
func (s *Service) WatchContainers(ctx context.Context) *ContainerList {
	return watchContainers(ctx, s.containers)
}
