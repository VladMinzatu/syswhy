// Package ig runs Inspektor Gadget (IG) gadgets embedded in the binary,
// through IG's Go library. It is the only package that imports IG.
package ig

import (
	"context"
	"embed"
	"fmt"
	"io"
	"io/fs"

	"github.com/sirupsen/logrus"
	orasoci "oras.land/oras-go/v2/content/oci"

	gadgetcontext "github.com/inspektor-gadget/inspektor-gadget/pkg/gadget-context"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/operators"
	_ "github.com/inspektor-gadget/inspektor-gadget/pkg/operators/ebpf"
	ocihandler "github.com/inspektor-gadget/inspektor-gadget/pkg/operators/oci-handler"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/operators/simple"
	_ "github.com/inspektor-gadget/inspektor-gadget/pkg/operators/wasm"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/runtime/local"
)

// The gadgets' OCI layout is generated at build time from gadgets/ (see the
// Dockerfile); the checked-in directory holds only a placeholder. Images are
// verified when built, and IG doesn't verify images from an explicit target.
//
//go:embed all:oci
var embedded embed.FS

// igVersion tags the embedded IG gadgets. It must match the IG module version
// in go.mod, as the build script does; a unit test checks this.
const igVersion = "v0.58.1"

// subscriberPriority runs our subscribers after IG's own operators, which use
// lower priorities.
const subscriberPriority = 50000

// gadgetRef is the reference of an embedded IG gadget, e.g. "trace_exec".
func gadgetRef(name string) string {
	return "ghcr.io/inspektor-gadget/gadget/" + name + ":" + igVersion
}

// Tracer runs embedded gadgets.
type Tracer struct {
	gadgets fs.FS
}

// New returns a Tracer. IG logs through logrus's global logger, which New
// points at logs.
func New(logs io.Writer) *Tracer {
	logrus.SetOutput(logs)
	gadgets, _ := fs.Sub(embedded, "oci") // cannot fail: "oci" is a valid path
	return &Tracer{gadgets: gadgets}
}

// run runs the embedded gadget ref until ctx is done. onInit is called once
// the gadget's data sources exist, to subscribe to them.
//
// IG exits the process if debugfs or tracefs is not mounted (see the run
// flags in the Makefile).
func (t *Tracer) run(ctx context.Context, ref string, onInit func(operators.GadgetContext) error) error {
	target, err := orasoci.NewFromFS(ctx, t.gadgets)
	if err != nil {
		return fmt.Errorf("opening embedded gadgets (built without them?): %w", err)
	}
	gctx := gadgetcontext.New(ctx, ref,
		gadgetcontext.WithDataOperators(ocihandler.OciHandler, simple.New("syswhy", simple.OnInit(onInit))),
		gadgetcontext.WithOrasReadonlyTarget(target))

	rt := local.New()
	if err := rt.Init(nil); err != nil {
		return fmt.Errorf("initializing IG runtime: %w", err)
	}
	defer rt.Close()
	if err := rt.RunGadget(gctx, nil, nil); err != nil {
		return fmt.Errorf("running %s: %w", ref, err)
	}
	return nil
}
