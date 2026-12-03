package ig

import (
	"runtime/debug"
	"strings"
	"testing"

	"github.com/inspektor-gadget/inspektor-gadget/pkg/datasource"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/gadget-service/api"

	"github.com/VladMinzatu/syswhy/internal/domain"
)

// execSource builds a data source with trace_exec's fields, minus skip.
func execSource(t *testing.T, skip string) datasource.DataSource {
	t.Helper()
	ds, err := datasource.New(datasource.TypeSingle, "exec")
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]api.Kind{
		"proc.pid":  api.Kind_Uint32,
		"proc.comm": api.Kind_CString,
		"args":      api.Kind_CString,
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
	for _, err := range []error{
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
	want := domain.ExecEvent{PID: 42, Comm: "ls", Args: "ls -l /tmp"}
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

func TestImageTagMatchesModule(t *testing.T) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		t.Fatal("no build info")
	}
	for _, dep := range info.Deps {
		if dep.Path == "github.com/inspektor-gadget/inspektor-gadget" {
			if !strings.HasSuffix(traceExecImage, ":"+dep.Version) {
				t.Fatalf("%s does not match IG module version %s", traceExecImage, dep.Version)
			}
			return
		}
	}
	t.Fatal("IG module not in build info")
}
