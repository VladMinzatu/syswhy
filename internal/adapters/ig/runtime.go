// Package ig runs Inspektor Gadget (IG) gadgets embedded in the binary,
// through IG's Go library. It is the only package that imports IG.
package ig

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/sirupsen/logrus"
	orasoci "oras.land/oras-go/v2/content/oci"

	containercollection "github.com/inspektor-gadget/inspektor-gadget/pkg/container-collection"
	gadgetcontext "github.com/inspektor-gadget/inspektor-gadget/pkg/gadget-context"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/gadget-service/api"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/operators"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/operators/common"
	_ "github.com/inspektor-gadget/inspektor-gadget/pkg/operators/ebpf"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/operators/localmanager"
	ocihandler "github.com/inspektor-gadget/inspektor-gadget/pkg/operators/oci-handler"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/operators/simple"
	_ "github.com/inspektor-gadget/inspektor-gadget/pkg/operators/wasm"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/runtime/local"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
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

// Tracer runs embedded gadgets (service.Backend).
type Tracer struct {
	gadgets     fs.FS
	collections *Collections
}

// New returns a Tracer whose gadgets target containers in collections. IG
// logs through logrus's global logger, which New points at logs.
func New(logs io.Writer, collections *Collections) *Tracer {
	logrus.SetOutput(logs)
	gadgets, _ := fs.Sub(embedded, "oci") // cannot fail: "oci" is a valid path
	return &Tracer{gadgets: gadgets, collections: collections}
}

// run runs the embedded gadget ref on scope until ctx is done. onInit is
// called once the gadget's data sources exist, to subscribe to them.
//
// IG exits the process if debugfs or tracefs is not mounted (see the run
// flags in the Makefile).
func (t *Tracer) run(ctx context.Context, ref string, scope model.Scope, onInit func(operators.GadgetContext) error) error {
	target, err := orasoci.NewFromFS(ctx, t.gadgets)
	if err != nil {
		return fmt.Errorf("opening embedded gadgets (built without them?): %w", err)
	}
	ops := []operators.DataOperator{ocihandler.OciHandler}
	var params api.ParamValues
	if !scope.Host {
		cc, tc, err := t.collections.get()
		if err != nil {
			return fmt.Errorf("targeting containers: %w", err)
		}
		if params, err = containerParams(scope, containerName(cc)); err != nil {
			return err
		}
		ops = append(ops, localmanager.NewLocalManager(cc, tc))
	}
	ops = append(ops, simple.New("syswhy", simple.OnInit(onInit)))

	gctx := gadgetcontext.New(ctx, ref,
		gadgetcontext.WithDataOperators(ops...),
		gadgetcontext.WithOrasReadonlyTarget(target))

	rt := local.New()
	if err := rt.Init(nil); err != nil {
		return fmt.Errorf("initializing IG runtime: %w", err)
	}
	defer rt.Close()
	if err := rt.RunGadget(gctx, nil, params); err != nil {
		return fmt.Errorf("running %s: %w", ref, err)
	}
	return nil
}

// localManagerParam is the key of a localmanager instance param.
func localManagerParam(key string) string {
	return "operator." + localmanager.OperatorName + "." + key
}

// containerParams translates a container scope into localmanager params, to
// filter in eBPF by the containers' mount namespaces. localmanager selects
// by runtime container name, which is unique per host, so IDs are looked up
// with name.
//
// Host scope doesn't use localmanager: with collections passed in
// (NewLocalManager), its host mode attaches a nil container and deadlocks
// (IG v0.58.1).
func containerParams(scope model.Scope, name func(model.ContainerID) (string, bool)) (api.ParamValues, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if scope.Host {
		return nil, errors.New("host scope needs no container params")
	}
	names := make([]string, 0, len(scope.Containers))
	for _, id := range scope.Containers {
		n, ok := name(id)
		if !ok || n == "" {
			return nil, fmt.Errorf("container %s not found", id.Short())
		}
		names = append(names, n)
	}
	return api.ParamValues{localManagerParam(common.ParamContainerName): strings.Join(names, ",")}, nil
}

// containerOf attributes events to containers by mount namespace, or is nil
// if container collections aren't available.
type containerOf func(mntns uint64) *model.ContainerID

// attribution returns the containerOf for this tracer's collections.
func (t *Tracer) attribution() containerOf {
	cc, _, err := t.collections.get()
	if err != nil {
		return nil
	}
	return func(mntns uint64) *model.ContainerID {
		c := cc.LookupContainerByMntns(mntns)
		if c == nil {
			return nil
		}
		id := model.ContainerID(c.Runtime.ContainerID)
		return &id
	}
}

// containerName looks up container names in cc.
func containerName(cc *containercollection.ContainerCollection) func(model.ContainerID) (string, bool) {
	return func(id model.ContainerID) (string, bool) {
		c := cc.GetContainer(string(id))
		if c == nil {
			return "", false
		}
		return c.Runtime.ContainerName, true
	}
}
