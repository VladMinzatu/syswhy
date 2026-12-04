package ig

import (
	"context"
	"fmt"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// backendName labels this backend's tools.
const backendName = "ig"

// Tools lists the tools this backend runs (service.Backend).
func (t *Tracer) Tools() []model.Tool {
	return []model.Tool{{
		ID:      model.ExecTool,
		Title:   "Process executions",
		Help:    "Every program started, with its arguments.",
		Backend: backendName,
	}}
}

// Run runs tool on scope until ctx is done (service.Backend).
func (t *Tracer) Run(ctx context.Context, tool model.ToolID, scope model.Scope, emit func(model.Event)) error {
	switch tool {
	case model.ExecTool:
		return t.traceExec(ctx, scope, emit)
	}
	return fmt.Errorf("ig: unknown tool %q", tool)
}
