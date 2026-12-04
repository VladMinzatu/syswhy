package ig

import (
	"context"
	"io"
	"maps"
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
		"proc.mntns_id": api.Kind_Uint64,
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
	const bootNs, mntns = 5_000_000_000, 4026532000
	web := model.ContainerID("0123456789abcdef")
	byMntns := func(n uint64) *model.ContainerID {
		if n == mntns {
			return &web
		}
		return nil
	}
	tests := []struct {
		name        string
		containerOf containerOf
		want        *model.ContainerID
	}{
		{"in a container", byMntns, &web},
		{"on the host", func(uint64) *model.ContainerID { return nil }, nil},
		{"without container collections", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ds := execSource(t, "")
			p, err := ds.NewPacketSingle()
			if err != nil {
				t.Fatal(err)
			}
			for _, err := range []error{
				ds.GetField("timestamp_raw").PutUint64(p, bootNs),
				ds.GetField("proc.pid").PutUint32(p, 42),
				ds.GetField("proc.comm").PutString(p, "ls"),
				ds.GetField("args").PutString(p, "ls -l /tmp"),
				ds.GetField("proc.mntns_id").PutUint64(p, mntns),
			} {
				if err != nil {
					t.Fatal(err)
				}
			}

			dec, err := newExecDecoder(ds, tt.containerOf)
			if err != nil {
				t.Fatal(err)
			}
			got, err := dec.decode(p)
			if err != nil {
				t.Fatal(err)
			}
			if (got.Origin.Container == nil) != (tt.want == nil) ||
				(tt.want != nil && *got.Origin.Container != *tt.want) {
				t.Errorf("container = %v, want %v", got.Origin.Container, tt.want)
			}
			got.Origin.Container = nil
			want := model.Event{
				Tool:   model.ExecTool,
				Origin: model.Origin{Time: wallTime(bootNs), PID: 42, Comm: "ls"},
				Data:   model.ExecData{Args: "ls -l /tmp"},
			}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestDecoderRequiresFields(t *testing.T) {
	_, err := newExecDecoder(execSource(t, "args"), nil)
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

func TestBackendRejectsUnknownTool(t *testing.T) {
	tr := New(io.Discard, NewCollections())
	if err := tr.Run(context.Background(), "nope", model.HostScope(), nil); err == nil {
		t.Error("expected an error for an unknown tool")
	}
}

func TestContainerParams(t *testing.T) {
	names := map[model.ContainerID]string{"aaa": "web", "bbb": "db", "nameless": ""}
	lookup := func(id model.ContainerID) (string, bool) {
		n, ok := names[id]
		return n, ok
	}
	tests := []struct {
		name  string
		scope model.Scope
		want  api.ParamValues // nil: expect an error
	}{
		{"host", model.HostScope(), nil},
		{"one container", model.Scope{Containers: []model.ContainerID{"aaa"}},
			api.ParamValues{"operator.LocalManager.containername": "web"}},
		{"containers", model.Scope{Containers: []model.ContainerID{"aaa", "bbb"}},
			api.ParamValues{"operator.LocalManager.containername": "web,db"}},
		{"unknown container", model.Scope{Containers: []model.ContainerID{"aaa", "zzz"}}, nil},
		{"container without name", model.Scope{Containers: []model.ContainerID{"nameless"}}, nil},
		{"invalid scope", model.Scope{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := containerParams(tt.scope, lookup)
			if tt.want == nil {
				if err == nil {
					t.Fatalf("expected an error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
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
