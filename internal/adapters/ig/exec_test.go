package ig

import (
	"context"
	"io"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/inspektor-gadget/inspektor-gadget/pkg/datasource"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/gadget-service/api"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// execSource builds a data source with trace_exec's fields, minus skip.
func execSource(t *testing.T, skip string) datasource.DataSource {
	t.Helper()
	ds, err := datasource.New(datasource.TypeSingle, "exec")
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]api.Kind{
		"timestamp_raw": api.Kind_Uint64,
		"proc.pid":      api.Kind_Uint32,
		"proc.comm":     api.Kind_CString,
		"args":          api.Kind_CString,
	}
	for name, kind := range fields {
		if name == skip {
			continue
		}
		if _, err := ds.AddField(name, kind); err != nil {
			t.Fatal(err)
		}
	}
	return ds
}

func TestDecodeExec(t *testing.T) {
	ds := execSource(t, "")
	p, err := ds.NewPacketSingle()
	if err != nil {
		t.Fatal(err)
	}
	const bootNs = 5_000_000_000
	for _, err := range []error{
		ds.GetField("timestamp_raw").PutUint64(p, bootNs),
		ds.GetField("proc.pid").PutUint32(p, 42),
		ds.GetField("proc.comm").PutString(p, "ls"),
		ds.GetField("args").PutString(p, "ls -l /tmp"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	dec, err := newExecDecoder(ds)
	if err != nil {
		t.Fatal(err)
	}
	got, err := dec.decode(p)
	if err != nil {
		t.Fatal(err)
	}
	want := model.Event{
		Tool:   model.ExecTool,
		Origin: model.Origin{Time: wallTime(bootNs), PID: 42, Comm: "ls"},
		Data:   model.ExecData{Args: "ls -l /tmp"},
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDecoderRequiresFields(t *testing.T) {
	_, err := newExecDecoder(execSource(t, "args"))
	if err == nil || !strings.Contains(err.Error(), `"args"`) {
		t.Fatalf("expected an error naming the missing field, got %v", err)
	}
}

func TestWallTimeIsAfterBoot(t *testing.T) {
	// 1s after boot is earlier than 2s after boot, and both are in the past.
	a, b := wallTime(1_000_000_000), wallTime(2_000_000_000)
	if b.Sub(a) != time.Second || !b.Before(time.Now()) {
		t.Errorf("wallTime(1s)=%v, wallTime(2s)=%v", a, b)
	}
}

func TestBackendRejectsContainerScopeAndUnknownTool(t *testing.T) {
	tr := New(io.Discard)
	ctx := context.Background()
	if err := tr.Run(ctx, model.ExecTool, model.Scope{Containers: []model.ContainerID{"c"}}, nil); err == nil {
		t.Error("expected an error for a container scope")
	}
	if err := tr.Run(ctx, "nope", model.HostScope(), nil); err == nil {
		t.Error("expected an error for an unknown tool")
	}
}

func TestGadgetVersionMatchesModule(t *testing.T) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		t.Fatal("no build info")
	}
	for _, dep := range info.Deps {
		if dep.Path == "github.com/inspektor-gadget/inspektor-gadget" {
			if igVersion != dep.Version {
				t.Fatalf("igVersion %s does not match IG module version %s", igVersion, dep.Version)
			}
			return
		}
	}
	t.Fatal("IG module not in build info")
}
