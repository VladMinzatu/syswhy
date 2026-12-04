package ig

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/inspektor-gadget/inspektor-gadget/pkg/datasource"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/gadgets"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/operators"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// traceExec streams exec events on scope from the trace_exec gadget until
// ctx is done.
func (t *Tracer) traceExec(ctx context.Context, scope model.Scope, emit func(model.Event)) error {
	return t.run(ctx, gadgetRef("trace_exec"), scope, func(gctx operators.GadgetContext) error {
		ds, ok := gctx.GetDataSources()["exec"]
		if !ok {
			return errors.New("trace_exec has no exec data source")
		}
		dec, err := newExecDecoder(ds, t.attribution())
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
	})
}

// execDecoder maps trace_exec records to domain events.
type execDecoder struct {
	ts, pid, comm, args, mntns datasource.FieldAccessor
	containerOf                containerOf // nil: no attribution
}

func newExecDecoder(ds datasource.DataSource, containerOf containerOf) (*execDecoder, error) {
	var errs []error
	field := func(name string) datasource.FieldAccessor {
		f := ds.GetField(name)
		if f == nil {
			errs = append(errs, fmt.Errorf("trace_exec has no field %q", name))
		}
		return f
	}
	d := &execDecoder{
		ts:          field("timestamp_raw"),
		pid:         field("proc.pid"),
		comm:        field("proc.comm"),
		args:        field("args"),
		mntns:       field("proc.mntns_id"),
		containerOf: containerOf,
	}
	return d, errors.Join(errs...)
}

func (d *execDecoder) decode(data datasource.Data) (model.Event, error) {
	ts, err1 := d.ts.Uint64(data)
	pid, err2 := d.pid.Uint32(data)
	comm, err3 := d.comm.String(data)
	args, err4 := d.args.String(data)
	mntns, err5 := d.mntns.Uint64(data)
	var container *model.ContainerID
	if d.containerOf != nil && err5 == nil {
		container = d.containerOf(mntns)
	}
	if err := errors.Join(err1, err2, err3, err4, err5); err != nil {
		return model.Event{}, fmt.Errorf("decoding exec event: %w", err)
	}
	return model.Event{
		Tool: model.ExecTool,
		Origin: model.Origin{
			Time:      wallTime(ts),
			Container: container,
			PID:       int(pid),
			Comm:      comm,
		},
		Data: model.ExecData{Args: args},
	}, nil
}

// wallTime converts a gadget timestamp (ns since boot) to wall-clock time.
func wallTime(bootNs uint64) time.Time {
	return time.Unix(0, int64(gadgets.WallTimeFromBootTime(bootNs)))
}
