// Package app holds syswhy's use cases and the ports they need.
package app

import (
	"context"

	"github.com/VladMinzatu/syswhy/internal/domain"
)

// ExecTracer streams process executions on the host. TraceExec calls emit
// for each event until ctx is done or tracing fails.
type ExecTracer interface {
	TraceExec(ctx context.Context, emit func(domain.ExecEvent)) error
}
