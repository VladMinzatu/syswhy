package ig

import (
	"testing"
	"time"

	containercollection "github.com/inspektor-gadget/inspektor-gadget/pkg/container-collection"
	igtypes "github.com/inspektor-gadget/inspektor-gadget/pkg/types"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

func TestToContainer(t *testing.T) {
	started := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	var c containercollection.Container
	c.Runtime.BasicRuntimeMetadata = igtypes.BasicRuntimeMetadata{
		RuntimeName:        igtypes.RuntimeNameDocker,
		ContainerID:        "0123456789abcdef",
		ContainerName:      "web",
		ContainerPID:       4242,
		ContainerImageName: "nginx:1.29",
		ContainerStartedAt: igtypes.Time(started.UnixNano()),
	}
	got := toContainer(&c)
	want := model.Container{
		ID: "0123456789abcdef", Name: "web", Image: "nginx:1.29",
		Runtime: "docker", PID: 4242, StartedAt: started,
	}
	if !got.StartedAt.Equal(want.StartedAt) {
		t.Errorf("StartedAt = %v, want %v", got.StartedAt, want.StartedAt)
	}
	got.StartedAt, want.StartedAt = time.Time{}, time.Time{}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestToContainerUnknownStart(t *testing.T) {
	if got := toContainer(&containercollection.Container{}); !got.StartedAt.IsZero() {
		t.Errorf("StartedAt = %v, want zero", got.StartedAt)
	}
}

func TestQueueKeepsOrderAndSignals(t *testing.T) {
	var q queue[int]
	select {
	case <-q.ready():
		t.Fatal("empty queue signalled")
	default:
	}
	q.push(1)
	q.push(2)
	<-q.ready() // one token for both pushes
	q.push(3)
	if got := q.drain(); len(got) != 3 || got[0] != 1 || got[2] != 3 {
		t.Fatalf("drain = %v, want [1 2 3]", got)
	}
	if got := q.drain(); len(got) != 0 {
		t.Fatalf("second drain = %v, want empty", got)
	}
}
