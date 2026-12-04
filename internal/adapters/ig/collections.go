package ig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/cilium/ebpf/rlimit"

	containercollection "github.com/inspektor-gadget/inspektor-gadget/pkg/container-collection"
	runtimeclient "github.com/inspektor-gadget/inspektor-gadget/pkg/container-utils/runtime-client"
	containerutilstypes "github.com/inspektor-gadget/inspektor-gadget/pkg/container-utils/types"
	tracercollection "github.com/inspektor-gadget/inspektor-gadget/pkg/tracer-collection"
	igtypes "github.com/inspektor-gadget/inspektor-gadget/pkg/types"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/utils/host"
)

// Collections is IG's view of the host's Docker containers: a container
// collection, and a tracer collection over it that lets gadgets filter by
// container. It is created on first use and shared by container discovery
// and gadgets, so both see the same containers.
//
// Existing containers come from the Docker API; new ones are detected by
// watching the OCI runtime (runc) with fanotify, which needs CAP_SYS_ADMIN
// and the host's root at HOST_ROOT.
type Collections struct {
	once sync.Once
	cc   containercollection.ContainerCollection
	tc   *tracercollection.TracerCollection
	err  error
}

// NewCollections returns uninitialized collections. Call Close when done.
func NewCollections() *Collections { return &Collections{} }

var errClosed = errors.New("container collections closed")

// get returns the collections, creating them on first use.
func (c *Collections) get() (*containercollection.ContainerCollection, *tracercollection.TracerCollection, error) {
	c.once.Do(func() { c.err = c.initialize() })
	if c.err != nil {
		return nil, nil, c.err
	}
	return &c.cc, c.tc, nil
}

func (c *Collections) initialize() error {
	if err := host.Init(host.Config{}); err != nil {
		return fmt.Errorf("initializing IG host access: %w", err)
	}
	if err := rlimit.RemoveMemlock(); err != nil {
		return fmt.Errorf("removing memlock rlimit: %w", err)
	}
	socket := filepath.Join(host.HostRoot, runtimeclient.DockerDefaultSocketPath)
	if _, err := os.Stat(socket); err != nil {
		return fmt.Errorf("docker socket: %w", err)
	}
	runtimes := []*containerutilstypes.RuntimeConfig{{Name: igtypes.RuntimeNameDocker, SocketPath: socket}}

	tc, err := tracercollection.NewTracerCollection(&c.cc)
	if err != nil {
		return fmt.Errorf("creating tracer collection: %w", err)
	}
	// The options IG's localmanager uses, minus Kubernetes.
	err = c.cc.Initialize(
		containercollection.WithPubSub(),
		containercollection.WithOCIConfigEnrichment(),
		containercollection.WithCgroupEnrichment(),
		containercollection.WithLinuxNamespaceEnrichment(),
		containercollection.WithMultipleContainerRuntimesEnrichment(runtimes),
		containercollection.WithTracerCollection(tc),
		containercollection.WithProcEnrichment(),
		containercollection.WithContainerFanotifyEbpf(),
	)
	if err != nil {
		return fmt.Errorf("initializing container collection: %w", err)
	}
	c.tc = tc
	return nil
}

// Close releases the collections, if they were created. They can't be used
// afterwards.
func (c *Collections) Close() {
	c.once.Do(func() { c.err = errClosed })
	if c.err == nil {
		c.err = errClosed
		c.tc.Close()
		c.cc.Close()
	}
}
