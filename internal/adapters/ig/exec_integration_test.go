//go:build integration

package ig

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// TestIntegrationTraceExec runs the exec tool against the real kernel and
// expects to observe an exec of ours. It matches on args rather than PID,
// which may differ under nested PID namespaces (see CLAUDE.md).
func TestIntegrationTraceExec(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	marker := fmt.Sprintf("syswhy-marker-%d", time.Now().UnixNano())
	start := time.Now()
	seen := make(chan model.Event, 1)
	done := make(chan error, 1)
	go func() {
		done <- New(os.Stderr).Run(ctx, model.ExecTool, model.HostScope(), func(e model.Event) {
			if d, ok := e.Data.(model.ExecData); ok && strings.Contains(d.Args, marker) {
				select {
				case seen <- e:
				default:
				}
			}
		})
	}()

	// The gadget needs a moment to be pulled and attached, so exec until seen.
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case e := <-seen:
			t.Logf("observed %+v", e)
			// The kernel timestamp, converted to wall time, falls within the test.
			if e.Origin.Time.Before(start.Add(-time.Second)) || e.Origin.Time.After(time.Now().Add(time.Second)) {
				t.Errorf("event time %v outside the test's run (started %v)", e.Origin.Time, start)
			}
			cancel()
			if err := <-done; err != nil {
				t.Fatalf("tracing ended with error: %v", err)
			}
			return
		case err := <-done:
			t.Fatalf("tracing ended early: %v", err)
		case <-ctx.Done():
			t.Fatal("exec not observed before timeout")
		case <-tick.C:
			// Re-run this test binary, running no tests, with the marker as an arg.
			if err := exec.Command(os.Args[0], "-test.run=^$", marker).Run(); err != nil {
				t.Fatalf("exec: %v", err)
			}
		}
	}
}
