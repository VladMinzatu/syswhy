// Package servicetest provides fakes for the service package's ports.
package servicetest

import (
	"context"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// Backend is a fake service.Backend. Run emits Events, then returns Err if set;
// otherwise it waits for ctx and returns ctx.Err(), like a real tracer.
type Backend struct {
	ToolList []model.Tool
	Events   []model.Event
	Err      error
}

func (b *Backend) Tools() []model.Tool { return b.ToolList }

func (b *Backend) Run(ctx context.Context, _ model.ToolID, _ model.Scope, emit func(model.Event)) error {
	for _, e := range b.Events {
		emit(e)
	}
	if b.Err != nil {
		return b.Err
	}
	<-ctx.Done()
	return ctx.Err()
}
