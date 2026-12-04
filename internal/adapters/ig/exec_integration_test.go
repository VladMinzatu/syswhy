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

	"github.com/moby/moby/client"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// marker returns a unique string to find our execs by. Tests match on args
// rather than PID, which may differ under nested PID namespaces (see
// CLAUDE.md).
func marker(what string) string {
	return fmt.Sprintf("syswhy-%s-%d", what, time.Now().UnixNano())
}

// execHere re-runs this test binary, running no tests, with arg in its argv.
func execHere(t *testing.T, arg string) {
	t.Helper()
	if err := exec.Command(os.Args[0], "-test.run=^$", arg).Run(); err != nil {
		t.Fatalf("exec: %v", err)
	}
}

// execIn runs echo arg in container id.
func execIn(t *testing.T, ctx context.Context, cli *client.Client, id model.ContainerID, arg string) {
	t.Helper()
	created, err := cli.ExecCreate(ctx, string(id), client.ExecCreateOptions{Cmd: []string{"echo", arg}})
	if err != nil {
		t.Fatalf("exec create: %v", err)
	}
	if _, err := cli.ExecStart(ctx, created.ID, client.ExecStartOptions{Detach: true}); err != nil {
		t.Fatalf("exec start: %v", err)
	}
}

// argsOf returns an exec event's args.
func argsOf(e model.Event) string {
	d, _ := e.Data.(model.ExecData)
	return d.Args
}

// trace runs the exec tool on scope in the background, sending events whose
// args contain any of markers.
func trace(t *testing.T, ctx context.Context, scope model.Scope, markers ...string) (<-chan model.Event, <-chan error) {
	t.Helper()
	collections := NewCollections()
	t.Cleanup(collections.Close)
	events := make(chan model.Event, 64)
	done := make(chan error, 1)
	go func() {
		done <- New(os.Stderr, collections).Run(ctx, model.ExecTool, scope, func(e model.Event) {
			for _, m := range markers {
				if strings.Contains(argsOf(e), m) {
					select {
					case events <- e:
					default:
					}
				}
			}
		})
	}()
	return events, done
}

// TestIntegrationTraceExec runs the exec tool host-wide against the real
// kernel and expects to observe an exec of ours, attributed to the container
// the test runs in.
func TestIntegrationTraceExec(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	start := time.Now()
	m := marker("host")
	events, done := trace(t, ctx, model.HostScope(), m)

	// The gadget needs a moment to attach, so exec until seen.
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case e := <-events:
			t.Logf("observed %+v", e)
			// The kernel timestamp, converted to wall time, falls within the test.
			if e.Origin.Time.Before(start.Add(-time.Second)) || e.Origin.Time.After(time.Now().Add(time.Second)) {
				t.Errorf("event time %v outside the test's run (started %v)", e.Origin.Time, start)
			}
			// This test runs in a Docker container, which host scope
			// attributes events to.
			if e.Origin.Container == nil {
				t.Error("event not attributed to the test's container")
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
			execHere(t, m)
		}
	}
}

// TestIntegrationTraceExecInContainer traces one container: execs in it are
// observed and attributed to it; execs elsewhere are not observed.
func TestIntegrationTraceExecInContainer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cli := docker(t, ctx)
	target := runContainer(t, ctx, cli, marker("it-target"))

	inside, outside := marker("inside"), marker("outside")
	events, done := trace(t, ctx, model.Scope{Containers: []model.ContainerID{target}}, inside, outside)

	check := func(e model.Event) (insideSeen bool) {
		if strings.Contains(argsOf(e), outside) {
			t.Errorf("observed an exec outside the target container: %+v", e)
			return false
		}
		t.Logf("observed %+v", e)
		if c := e.Origin.Container; c == nil || *c != target {
			t.Errorf("event attributed to %v, want %s", c, target)
		}
		return true
	}

	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case e := <-events:
			if !check(e) {
				continue
			}
			// Exec outside once more, and give it time to (not) show up.
			execHere(t, outside)
			time.Sleep(time.Second)
			for len(events) > 0 {
				check(<-events)
			}
			cancel()
			if err := <-done; err != nil {
				t.Fatalf("tracing ended with error: %v", err)
			}
			return
		case err := <-done:
			t.Fatalf("tracing ended early: %v", err)
		case <-ctx.Done():
			t.Fatal("exec in container not observed before timeout")
		case <-tick.C:
			execHere(t, outside)
			execIn(t, ctx, cli, target, inside)
		}
	}
}
