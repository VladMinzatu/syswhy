// Package apptest provides fakes of the app ports for tests.
package apptest

import (
	"context"

	"github.com/VladMinzatu/syswhy/internal/domain"
)

// ExecTracer emits Events, then returns Err.
type ExecTracer struct {
	Events []domain.ExecEvent
	Err    error
}

func (f ExecTracer) TraceExec(_ context.Context, emit func(domain.ExecEvent)) error {
	for _, e := range f.Events {
		emit(e)
	}
	return f.Err
}
