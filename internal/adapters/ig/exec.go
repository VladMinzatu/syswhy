// Package ig runs Inspektor Gadget (IG) gadgets through IG's Go library. It
// is the only package that imports IG.
package ig

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/sirupsen/logrus"

	"github.com/inspektor-gadget/inspektor-gadget/pkg/datasource"
	gadgetcontext "github.com/inspektor-gadget/inspektor-gadget/pkg/gadget-context"
	apihelpers "github.com/inspektor-gadget/inspektor-gadget/pkg/gadget-service/api-helpers"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/operators"
	_ "github.com/inspektor-gadget/inspektor-gadget/pkg/operators/ebpf"
	ocihandler "github.com/inspektor-gadget/inspektor-gadget/pkg/operators/oci-handler"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/operators/simple"
	_ "github.com/inspektor-gadget/inspektor-gadget/pkg/operators/wasm"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/runtime/local"

	"github.com/VladMinzatu/syswhy/internal/domain"
)

// traceExecImage is pulled from the registry on first use (signature
// verified, then cached in IG's local store). Its tag must match the IG
// module version in go.mod; a unit test checks this.
const traceExecImage = "ghcr.io/inspektor-gadget/gadget/trace_exec:v0.58.1"

// subscriberPriority runs our subscriber after IG's own operators, which use
// lower priorities.
const subscriberPriority = 50000

// initOCIHandler initializes IG's OCI handler with its default global params,
// which enable signature verification. Without this, IG silently skips
// verification. IG allows it only once per process.
var initOCIHandler = sync.OnceValue(func() error {
	h := ocihandler.OciHandler
	if err := h.Init(apihelpers.ToParamDescs(h.GlobalParams()).ToParams()); err != nil {
		return fmt.Errorf("initializing IG OCI handler: %w", err)
	}
	return nil
})

// Tracer runs IG gadgets.
type Tracer struct{}

// New returns a Tracer. IG logs through logrus's global logger, which New
// points at logs.
func New(logs io.Writer) *Tracer {
	logrus.SetOutput(logs)
	return &Tracer{}
}

// TraceExec streams exec events from the trace_exec gadget until ctx is done.
//
// IG exits the process if debugfs or tracefs is not mounted (see the run
// flags in the Makefile).
func (t *Tracer) TraceExec(ctx context.Context, emit func(domain.ExecEvent)) error {
	if err := initOCIHandler(); err != nil {
		return err
	}
	sub := simple.New("syswhy", simple.OnInit(func(gctx operators.GadgetContext) error {
		ds, ok := gctx.GetDataSources()["exec"]
		if !ok {
			return errors.New("trace_exec has no exec data source")
		}
		dec, err := newExecDecoder(ds)
		if err != nil {
			return err
		}
		return ds.Subscribe(func(_ datasource.DataSource, data datasource.Data) error {
			e, err := dec.decode(data)
			if err != nil {
				return err
			}
			emit(e)
			return nil
		}, subscriberPriority)
	}))
	gctx := gadgetcontext.New(ctx, traceExecImage,
		gadgetcontext.WithDataOperators(ocihandler.OciHandler, sub))

	rt := local.New()
	if err := rt.Init(nil); err != nil {
		return fmt.Errorf("initializing IG runtime: %w", err)
	}
	defer rt.Close()
	if err := rt.RunGadget(gctx, nil, nil); err != nil {
		return fmt.Errorf("running trace_exec: %w", err)
	}
	return nil
}

// execDecoder maps trace_exec records to domain events.
type execDecoder struct {
	pid, comm, args datasource.FieldAccessor
}

func newExecDecoder(ds datasource.DataSource) (*execDecoder, error) {
	var errs []error
	field := func(name string) datasource.FieldAccessor {
		f := ds.GetField(name)
		if f == nil {
			errs = append(errs, fmt.Errorf("trace_exec has no field %q", name))
		}
		return f
	}
	d := &execDecoder{pid: field("proc.pid"), comm: field("proc.comm"), args: field("args")}
	return d, errors.Join(errs...)
}

func (d *execDecoder) decode(data datasource.Data) (domain.ExecEvent, error) {
	pid, err1 := d.pid.Uint32(data)
	comm, err2 := d.comm.String(data)
	args, err3 := d.args.String(data)
	if err := errors.Join(err1, err2, err3); err != nil {
		return domain.ExecEvent{}, fmt.Errorf("decoding exec event: %w", err)
	}
	return domain.ExecEvent{PID: int(pid), Comm: comm, Args: args}, nil
}
